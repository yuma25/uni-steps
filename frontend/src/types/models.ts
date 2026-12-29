export interface MeInfo {
  id: string;
  name: string;
  email: string;
  avatar_url: string;
  push_subscription_count: number;
}

export interface GroupMember {
  user_id: string;
  name: string;
  email: string;
  avatar_url: string;
  role: 'owner' | 'member';
  joined_at: string;
}

export interface Group {
  id: string;
  name: string;
  invite_code: string;
  has_line_token: boolean;
  has_line_config: boolean;
  line_channel_token?: string;
  line_group_id?: string;
  shared_drive_url: string;
  test_notification_message: string;
  remind_intervals: number[];
  ai_character: 'default' | 'strict' | 'kind' | 'cool';
  summary_morning_time: string;
  summary_evening_time: string;
  last_synced_at: string | null;
  created_at: string;
  members: GroupMember[];
}

export interface TaskProgress {
  user_id: string;
  user_name: string;
  avatar_url: string;
  is_completed: boolean;
  updated_at: string;
}

export interface Task {
  id: string;
  group_id: string;
  source: 'manual' | 'google_classroom';
  external_id?: string;
  creator_id: string | null;
  title: string;
  subject: string;
  description: string;
  link_url: string;
  deadline: string | null;
  is_lms_deadline_set: boolean;
  created_at: string;
  updated_at: string;
  progresses: TaskProgress[];
}

export interface SyncResponse {
  synced_task_count: number;
  synced_members: number;
  failed_members: string[];
  tasks: Task[];
}

export interface NotificationLog {
  id: string;
  group_id: string;
  user_id: string | null;
  type: 'remind' | 'summary' | 'test';
  message: string;
  created_at: string;
}

export interface PushSendResult {
  sent_count: number;
  failed_count: number;
  removed_count: number;
}

export interface GroupPostComment {
  id: string;
  post_id: string;
  author_id: string | null;
  author_name: string;
  author_avatar_url: string;
  body: string;
  created_at: string;
}

export interface GroupPost {
  id: string;
  group_id: string;
  author_id: string | null;
  author_name: string;
  author_avatar_url: string;
  subject: string;
  title: string;
  body: string;
  is_pinned: boolean;
  created_at: string;
  updated_at: string;
  comments: GroupPostComment[];
}

export interface DriveItem {
  id: string;
  name: string;
  mime_type: string;
  is_folder: boolean;
  size: number;
  web_view_link: string;
  modified_time: string | null;
}
