export interface User {
  id: number
  email: string
  username: string
  is_admin: boolean
}

export type TaskStatus =
  | 'queued'
  | 'downloading'
  | 'paused'
  | 'completed'
  | 'failed'
  | 'cancelled'
  | 'deleted'
  | 'processing'

export interface TaskItem {
  id: string
  url: string
  filename: string
  status: TaskStatus
  progress: number
  size: number
  size_text: string
  error?: string
  created_at: string
  file_id?: number
  content_type?: string
  sha256?: string
  expires_at?: string | null
  can_retry: boolean
  can_pause: boolean
  can_resume: boolean
  dedup: boolean
}

export interface ProgressEvent {
  percent: number
  speed: number
  total: number
  loaded: number
  status: string
  error?: string
}

export interface ShareItem {
  id: number
  token: string
  url: string
  filename: string
  size: number
  expires_at: string | null
  download_count: number
  max_downloads: number
  has_password: boolean
  created_at: string
}

export interface ScheduledItem {
  ID: number
  Name: string
  URL: string
  Cron: string
  Enabled: boolean
  LastRunAt: string | null
  LastError: string
  RunCount: number
}

export interface SystemStatus {
  hostname: string
  platform: string
  uptime: number
  cpu_usage: number
  cpu_cores: number
  memory_total: number
  memory_used: number
  memory_usage: number
  disk_total: number
  disk_used: number
  disk_usage: number
  app_uptime: number
  active_tasks: number
  total_tasks: number
  goroutines: number
  network_in: number
  network_out: number
  location?: {
    country: string
    regionName: string
    city: string
    countryCode: string
    isp?: string
    query?: string
  }
}

export interface AdminOverview {
  users: number
  files: number
  tasks: number
  shares: number
  scheduled: number
  storage_bytes: number
  storage_health: string
  storage_error: string
}

export interface SettingItem {
  key: string
  value: string
  description: string
  secret: boolean
  is_set: boolean
}

export interface AdminUser {
  id: number
  email: string
  username: string
  is_admin: boolean
  is_active: boolean
  storage_used: number
  storage_quota: number
  task_count: number
  created_at: string
}

export type VerifyScene = 'register' | 'login' | 'reset' | 'change'

export interface PublicConfig {
  allow_registration: boolean
  allow_anonymous: boolean
  allow_password_reset: boolean
  verify_register: boolean
  verify_login: boolean
  verify_enabled: boolean
  max_file_size_mb: number
  queue_enabled: boolean
}

export interface FileItem {
  id: number
  filename: string
  size: number
  content_type: string
  sha256?: string
  provider?: string
  created_at: string
  expires_at?: string | null
  deleted_at?: string | null
  has_thumbnail: boolean
  previewable: boolean
}

export interface FileListResult {
  items: FileItem[]
  total: number
  page: number
  size: number
}

export interface TeamItem {
  id: number
  name: string
  description: string
  owner_id: number
  role: string
  member_count: number
  file_count: number
  created_at: string
}

export interface TeamMemberItem {
  user_id: number
  username: string
  email: string
  role: string
  joined_at: string
}

export interface StatPoint {
  id: number
  date: string
  downloads: number
  bytes_in: number
  bytes_out: number
  new_users: number
  updated_at: string
}

export interface StatsSummary {
  file_count: number
  total_bytes: number
  total_tasks: number
  trend: StatPoint[]
  hot_files: Array<{
    id: number
    filename: string
    size: number
    ref_count: number
    created_at: string
  }>
}

export interface VisitorLocation {
  ip: string
  location: {
    country: string
    countryCode: string
    region: string
    regionName: string
    city: string
    isp?: string
    query?: string
  } | null
  message?: string
}

export interface TaskAudit {
  client_ip: string
  user_agent: string
  referer: string
}
