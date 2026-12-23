import { apiClient } from '../client'
import type { PaginatedResponse } from '@/types'

export type AdminTaskType =
  | 'usage_cleanup'
  | 'openai_reauth'
  | 'session_export'
  | 'batch_image'
  | 'scheduled_test'
  | 'prompt_audit'

export interface AdminTask {
  type: AdminTaskType
  id: string
  title: string
  status: string
  stage?: string
  summary?: string
  error?: string
  created_at: string
  started_at?: string
  finished_at?: string
}

export interface AdminTaskLog {
  time?: string
  level: 'info' | 'warn' | 'error' | string
  message: string
}

export interface AdminTaskDetail {
  task: AdminTask
  logs: AdminTaskLog[]
}

export type AdminTaskListResponse = PaginatedResponse<AdminTask>

export interface AdminTaskListParams {
  type?: string
  status?: string
  q?: string
  page?: number
  page_size?: number
}

export const adminTasksAPI = {
  async list(params: AdminTaskListParams = {}, signal?: AbortSignal): Promise<AdminTaskListResponse> {
    const { data } = await apiClient.get<AdminTaskListResponse>('/admin/tasks', { params, signal })
    return data
  },

  async detail(type: AdminTaskType, id: string, signal?: AbortSignal): Promise<AdminTaskDetail> {
    const { data } = await apiClient.get<AdminTaskDetail>(`/admin/tasks/${type}/${encodeURIComponent(id)}`, { signal })
    return data
  }
}
