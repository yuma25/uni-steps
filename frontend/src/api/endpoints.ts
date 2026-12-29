import { apiClient } from './client';
import type {
  DriveItem,
  Group,
  GroupPost,
  GroupPostComment,
  MeInfo,
  NotificationLog,
  PushSendResult,
  SyncResponse,
  Task,
} from '../types/models';

export const authApi = {
  getMe: async (): Promise<MeInfo> => {
    const { data } = await apiClient.get<MeInfo>('/api/me');
    return data;
  },
  exchangeSession: async (code: string): Promise<void> => {
    await apiClient.post('/api/auth/exchange', { code });
  },
  logout: async (): Promise<void> => {
    await apiClient.post('/api/auth/logout');
  },
};

export const groupApi = {
  listMine: async (): Promise<Group[]> => {
    const { data } = await apiClient.get<Group[]>('/api/groups');
    return data;
  },
  create: async (name: string): Promise<Group> => {
    const { data } = await apiClient.post<Group>('/api/groups', { name });
    return data;
  },
  join: async (inviteCode: string): Promise<Group> => {
    const { data } = await apiClient.post<Group>('/api/groups/join', {
      invite_code: inviteCode,
    });
    return data;
  },
  get: async (groupId: string): Promise<Group> => {
    const { data } = await apiClient.get<Group>(`/api/groups/${groupId}`);
    return data;
  },
  updateSettings: async (
    groupId: string,
    payload: {
      name: string;
      remind_intervals: number[];
      ai_character: string;
      line_channel_token?: string;
      line_group_id?: string;
      shared_drive_url?: string;
      test_notification_message?: string;
      summary_morning_time: string;
      summary_evening_time: string;
    }
  ): Promise<Group> => {
    const { data } = await apiClient.patch<Group>(`/api/groups/${groupId}/settings`, payload);
    return data;
  },
  transferOwnership: async (groupId: string, newOwnerId: string): Promise<void> => {
    await apiClient.put(`/api/groups/${groupId}/owner`, { new_owner_id: newOwnerId });
  },
  leave: async (groupId: string): Promise<void> => {
    await apiClient.delete(`/api/groups/${groupId}/members/me`);
  },
  remove: async (groupId: string): Promise<void> => {
    await apiClient.delete(`/api/groups/${groupId}`);
  },
  getNotifications: async (groupId: string): Promise<NotificationLog[]> => {
    const { data } = await apiClient.get<NotificationLog[]>(
      `/api/groups/${groupId}/notifications`
    );
    return data;
  },
};

export const taskApi = {
  list: async (groupId: string): Promise<Task[]> => {
    const { data } = await apiClient.get<Task[]>(`/api/groups/${groupId}/tasks`);
    return data;
  },
  create: async (
    groupId: string,
    payload: {
      title: string;
      subject: string;
      description: string;
      link_url: string;
      deadline: string | null;
      assignee_ids: string[];
    }
  ): Promise<Task> => {
    const { data } = await apiClient.post<Task>(`/api/groups/${groupId}/tasks`, payload);
    return data;
  },
  update: async (
    taskId: string,
    payload: {
      title: string;
      subject: string;
      description: string;
      link_url: string;
      deadline: string | null;
      assignee_ids?: string[];
    }
  ): Promise<Task | { deleted: true }> => {
    const { data } = await apiClient.put<Task | { deleted: true }>(`/api/tasks/${taskId}`, payload);
    return data;
  },
  toggleProgress: async (taskId: string): Promise<{ is_completed: boolean }> => {
    const { data } = await apiClient.patch<{ is_completed: boolean }>(
      `/api/tasks/${taskId}/progress/toggle`
    );
    return data;
  },
  remove: async (taskId: string): Promise<void> => {
    await apiClient.delete(`/api/tasks/${taskId}`);
  },
  syncGroup: async (groupId: string): Promise<SyncResponse> => {
    const { data } = await apiClient.post<SyncResponse>(`/api/groups/${groupId}/tasks/sync`);
    return data;
  },
};

export const notificationApi = {
  getVapidPublicKey: async (): Promise<string> => {
    const { data } = await apiClient.get<{ public_key: string }>(
      '/api/notifications/vapid-public-key'
    );
    return data.public_key;
  },
  subscribe: async (subscription: PushSubscription): Promise<void> => {
    const json = subscription.toJSON();
    await apiClient.post('/api/notifications/subscriptions', {
      endpoint: json.endpoint,
      keys: {
        p256dh: json.keys?.p256dh || '',
        auth: json.keys?.auth || '',
      },
    });
  },
  unsubscribe: async (endpoint: string): Promise<void> => {
    await apiClient.delete('/api/notifications/subscriptions', {
      data: { endpoint },
    });
  },
  sendTest: async (groupId?: string, aiCharacter?: string): Promise<PushSendResult> => {
    const { data } = await apiClient.post<PushSendResult>('/api/notifications/test', {
      group_id: groupId,
      ai_character: aiCharacter,
    });
    return data;
  },
};

export const postApi = {
  list: async (groupId: string): Promise<GroupPost[]> => {
    const { data } = await apiClient.get<GroupPost[]>(`/api/groups/${groupId}/posts`);
    return data;
  },
  create: async (
    groupId: string,
    payload: {
      subject: string;
      title: string;
      body: string;
      is_pinned: boolean;
    }
  ): Promise<GroupPost> => {
    const { data } = await apiClient.post<GroupPost>(`/api/groups/${groupId}/posts`, payload);
    return data;
  },
  togglePin: async (postId: string): Promise<{ is_pinned: boolean }> => {
    const { data } = await apiClient.patch<{ is_pinned: boolean }>(`/api/posts/${postId}/pin`);
    return data;
  },
  remove: async (postId: string): Promise<void> => {
    await apiClient.delete(`/api/posts/${postId}`);
  },
  addComment: async (postId: string, body: string): Promise<GroupPostComment> => {
    const { data } = await apiClient.post<GroupPostComment>(`/api/posts/${postId}/comments`, {
      body,
    });
    return data;
  },
  deleteComment: async (commentId: string): Promise<void> => {
    await apiClient.delete(`/api/comments/${commentId}`);
  },
};

export const driveApi = {
  listFiles: async (
    groupId: string,
    folderId?: string
  ): Promise<{ folder_id: string; items: DriveItem[] }> => {
    const { data } = await apiClient.get<{ folder_id: string; items: DriveItem[] }>(
      `/api/groups/${groupId}/drive/files`,
      { params: folderId ? { folder_id: folderId } : undefined }
    );
    return data;
  },
  createFolder: async (groupId: string, parentId: string, name: string): Promise<DriveItem> => {
    const { data } = await apiClient.post<DriveItem>(`/api/groups/${groupId}/drive/folders`, {
      parent_id: parentId,
      name,
    });
    return data;
  },
  uploadFile: async (groupId: string, parentId: string, file: File): Promise<DriveItem> => {
    const formData = new FormData();
    formData.append('file', file);
    if (parentId) formData.append('parent_id', parentId);
    const { data } = await apiClient.post<DriveItem>(
      `/api/groups/${groupId}/drive/upload`,
      formData,
      { headers: { 'Content-Type': 'multipart/form-data' } }
    );
    return data;
  },
  trashFile: async (groupId: string, fileId: string): Promise<void> => {
    await apiClient.delete(`/api/groups/${groupId}/drive/files/${fileId}`);
  },
};
