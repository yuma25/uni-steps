package lms

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
	"golang.org/x/oauth2"
	"golang.org/x/sync/errgroup"
	"google.golang.org/api/classroom/v1"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"
)

// GoogleClassroomService は Google Classroom API v1 から課題と提出状況を高速並列取得するゲートウェイである．
type GoogleClassroomService struct {
	userRepo port.UserRepository
	oauthCfg *oauth2.Config
}

var _ port.LMSService = (*GoogleClassroomService)(nil)

func NewGoogleClassroomService(ur port.UserRepository, cfg *oauth2.Config) *GoogleClassroomService {
	return &GoogleClassroomService{
		userRepo: ur,
		oauthCfg: cfg,
	}
}

func (s *GoogleClassroomService) ProviderName() string {
	return domain.SourceGoogleClassroom
}

func (s *GoogleClassroomService) FetchUserTasks(ctx context.Context, userID string) ([]*domain.SyncedTaskInput, error) {
	user, err := s.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("ユーザー情報の取得に失敗しました: %w", err)
	}
	if user == nil || user.GoogleAccessToken == "" {
		return nil, fmt.Errorf("Google 連携トークンが存在しません")
	}

	var expiry time.Time
	if user.GoogleTokenExpiry != nil {
		expiry = *user.GoogleTokenExpiry
	}
	initialToken := &oauth2.Token{
		AccessToken:  user.GoogleAccessToken,
		RefreshToken: user.GoogleRefreshToken,
		Expiry:       expiry,
		TokenType:    "Bearer",
	}

	// トークンが実際にリフレッシュされた瞬間のみ DB を 1 回更新するキャッシュ付きラッパー
	ts := &cachedPersistentTokenSource{
		ctx:             ctx,
		userID:          userID,
		userRepo:        s.userRepo,
		source:          s.oauthCfg.TokenSource(ctx, initialToken),
		lastAccessToken: user.GoogleAccessToken,
	}

	client := oauth2.NewClient(ctx, ts)
	srv, err := classroom.NewService(ctx, option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("Classroom サービス初期化に失敗しました: %w", err)
	}

	coursesResp, err := srv.Courses.List().
		CourseStates("ACTIVE").
		Fields("courses(id,name)").
		Context(ctx).
		Do()
	if err != nil {
		return nil, fmt.Errorf("コース一覧の取得に失敗しました: %w", err)
	}

	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		loc = time.FixedZone("JST", 9*60*60)
	}

	var (
		allTasks []*domain.SyncedTaskInput
		mu       sync.Mutex
	)

	// コース単位の並列取得（Google API レート制限対策で同時実行数を制限）
	g, gCtx := errgroup.WithContext(ctx)
	g.SetLimit(5)

	for _, course := range coursesResp.Courses {
		c := course
		g.Go(func() error {
			// CourseWork と StudentSubmissions をさらに並列取得
			var (
				cwResp  *classroom.ListCourseWorkResponse
				subResp *classroom.ListStudentSubmissionsResponse
				cwErr   error
				subErr  error
			)

			var subWG sync.WaitGroup
			subWG.Add(2)
			go func() {
				defer subWG.Done()
				cwResp, cwErr = srv.Courses.CourseWork.List(c.Id).
					Fields(googleapi.Field("courseWork(id,title,description,alternateLink,dueDate,dueTime)")).
					Context(gCtx).
					Do()
			}()
			go func() {
				defer subWG.Done()
				subResp, subErr = srv.Courses.CourseWork.StudentSubmissions.List(c.Id, "-").
					Fields(googleapi.Field("studentSubmissions(courseWorkId,state)")).
					Context(gCtx).
					Do()
			}()
			subWG.Wait()

			if cwErr != nil || cwResp == nil {
				return nil // 一部コースで取得不可でも他コースは継続
			}

			submitted := make(map[string]bool)
			if subErr == nil && subResp != nil {
				for _, sub := range subResp.StudentSubmissions {
					if sub.State == "TURNED_IN" || sub.State == "RETURNED" {
						submitted[sub.CourseWorkId] = true
					}
				}
			}

			courseTasks := make([]*domain.SyncedTaskInput, 0, len(cwResp.CourseWork))
			for _, cw := range cwResp.CourseWork {
				var deadline *time.Time
				if cw.DueDate != nil {
					hour, min := 23, 59
					if cw.DueTime != nil {
						hour, min = int(cw.DueTime.Hours), int(cw.DueTime.Minutes)
					}
					dl := time.Date(
						int(cw.DueDate.Year), time.Month(cw.DueDate.Month), int(cw.DueDate.Day),
						hour, min, 0, 0, time.UTC,
					).In(loc)
					deadline = &dl
				}

				courseTasks = append(courseTasks, &domain.SyncedTaskInput{
					ExternalID:       cw.Id,
					Title:            cw.Title,
					Subject:          c.Name,
					Description:      cw.Description,
					LinkURL:          cw.AlternateLink,
					Deadline:         deadline,
					IsLMSDeadlineSet: cw.DueDate != nil,
					Progresses: []*domain.TaskProgress{
						{
							UserID:      userID,
							IsCompleted: submitted[cw.Id],
						},
					},
				})
			}

			mu.Lock()
			allTasks = append(allTasks, courseTasks...)
			mu.Unlock()
			return nil
		})
	}

	_ = g.Wait()
	return allTasks, nil
}

type cachedPersistentTokenSource struct {
	ctx             context.Context
	userID          string
	userRepo        port.UserRepository
	source          oauth2.TokenSource
	mu              sync.Mutex
	lastAccessToken string
}

func (ts *cachedPersistentTokenSource) Token() (*oauth2.Token, error) {
	token, err := ts.source.Token()
	if err != nil {
		return nil, err
	}

	ts.mu.Lock()
	changed := token.AccessToken != "" && token.AccessToken != ts.lastAccessToken
	if changed {
		ts.lastAccessToken = token.AccessToken
	}
	ts.mu.Unlock()

	if changed {
		var exp *time.Time
		if !token.Expiry.IsZero() {
			t := token.Expiry
			exp = &t
		}
		_ = ts.userRepo.UpdateGoogleToken(ts.ctx, ts.userID, token.AccessToken, token.RefreshToken, exp)
	}

	return token, nil
}
