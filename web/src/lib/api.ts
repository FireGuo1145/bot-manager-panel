const TOKEN_KEY = "bot_manager_jwt"
const GROUP_KEY = "bot_manager_group"

export function getAuthToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function getSavedGroup(): string | null {
  return localStorage.getItem(GROUP_KEY)
}

export function setAuthSession(token: string, groupOpenId: string) {
  localStorage.setItem(TOKEN_KEY, token)
  localStorage.setItem(GROUP_KEY, groupOpenId)
}

export function clearAuthSession() {
  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(GROUP_KEY)
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const token = getAuthToken()
  const headers = new Headers(init.headers)
  if (token) {
    headers.set("Authorization", `Bearer ${token}`)
  }
  if (!(init.body instanceof FormData) && !headers.has("Content-Type") && init.body) {
    headers.set("Content-Type", "application/json")
  }

  const res = await fetch(`/api/v1${path}`, { ...init, headers })
  if (res.status === 401) {
    clearAuthSession()
    throw new Error("登录状态已失效，请重新验证")
  }
  const text = await res.text()
  const data = text ? JSON.parse(text) : {}
  if (!res.ok) {
    throw new Error(data.error || `请求失败 (${res.status})`)
  }
  return data as T
}

export interface HealthInfo {
  status: string
  db_driver: string
  qq_bot_mode: string
  sandbox: boolean
  api_base: string
  ws_connected: boolean
  simulator: boolean
}

export interface DashboardStats {
  group_openid: string
  blocked_words: number
  active_rules: number
  violations_24h: number
  captcha_passed: number
  captcha_failed: number
  captcha_pending: number
}

export interface BlockedWord {
  id: number
  group_openid: string
  word: string
  match_type: "contains" | "exact" | "regex"
  weight: number
  category: string
  enabled: boolean
  created_at: string
}

export interface TXTImportResult {
  total_lines: number
  imported: number
  skipped: number
  errors?: string[]
}

export interface PunishmentPolicy {
  id: number
  group_openid: string
  enabled: boolean
  window_seconds: number
  delete_message: boolean
  notify_in_group: boolean
  reset_after_kick: boolean
  exempt_admins: boolean
  custom_warn_template: string
}

export interface PunishmentRule {
  id: number
  group_openid: string
  name: string
  trigger_type: "count" | "points"
  threshold: number
  action: "warn" | "mute" | "kick" | "ban"
  mute_duration_seconds: number
  reason_template: string
  priority: number
  enabled: boolean
}

export interface ViolationRecord {
  id: number
  group_openid: string
  member_openid: string
  matched_word: string
  points: number
  action_taken: string
  mute_seconds: number
  message_digest: string
  created_at: string
}

export interface CaptchaConfig {
  id: number
  group_openid: string
  enabled: boolean
  mode: string
  enabled_modes: string
  mute_on_join: boolean
  timeout_seconds: number
  max_attempts: number
  fail_action: "kick" | "keep_muted" | "none"
  timeout_action: "kick" | "keep_muted" | "none"
  welcome_message: string
  pass_message: string
  fail_message: string
  code_length: number
}

export interface CaptchaQuestion {
  id: number
  group_openid: string
  prompt: string
  options_json: string
  correct_index: number
  enabled: boolean
}

export interface CaptchaSession {
  id: number
  token: string
  group_openid: string
  member_openid: string
  mode: string
  prompt_text: string
  attempts: number
  max_attempts: number
  status: string
  expires_at: string
  created_at: string
}

export interface GroupInfo {
  id: number
  group_openid: string
  name: string
  command_prefix: string
  allow_no_slash: boolean
  join_broadcast_enabled: boolean
  join_reject_reason: string
  enabled: boolean
}

export interface JoinRequestRecord {
  id: number
  token: string
  group_openid: string
  member_openid: string
  username: string
  join_request_id: string
  apply_source: string
  verify_message: string
  status: "pending" | "approved" | "declined"
  handled_by: string
  handled_at?: string
  created_at: string
}

export interface GroupAdmin {
  id: number
  group_openid: string
  member_openid: string
  role: "owner" | "admin"
  nickname: string
}

export interface MockButton {
  id?: string
  render_data: { label: string; style: number }
  action: { type: number; data: string }
}

export interface MockAction {
  id: number
  type: "message" | "mute" | "unmute" | "kick" | "recall" | "ack_interaction"
  group_openid: string
  member_openid?: string
  content?: string
  markdown?: string
  keyboard?: { content?: { rows: { buttons: MockButton[] }[] } }
  image_base64?: string
  mute_seconds?: number
  message_id?: string
  timestamp: string
}

export const api = {
  health: () => request<HealthInfo>("/health"),

  // Auth
  submitLoginCode: (login_code: string) =>
    request<{
      session_id: number
      group_openid: string
      verify_code: string
      verify_expire_at: string
      status: string
    }>("/auth/login-code", {
      method: "POST",
      body: JSON.stringify({ login_code }),
    }),
  authStatus: (sessionId: number) =>
    request<{
      status: string
      group_openid: string
      token?: string
      verified_by?: string
    }>(`/auth/status/${sessionId}`),

  // Dashboard & Group
  stats: () => request<DashboardStats>("/dashboard/stats"),
  getGroup: () => request<{ group: GroupInfo; admins: GroupAdmin[] }>("/group"),
  updateGroup: (body: {
    name: string
    allow_no_slash: boolean
    join_broadcast_enabled: boolean
    join_reject_reason: string
    enabled: boolean
  }) => request<GroupInfo>("/group", { method: "PUT", body: JSON.stringify(body) }),
  addAdmin: (body: { member_openid: string; role: string; nickname: string }) =>
    request<GroupAdmin>("/group/admins", { method: "POST", body: JSON.stringify(body) }),
  deleteAdmin: (id: number) => request(`/group/admins/${id}`, { method: "DELETE" }),
  listJoinRequests: () => request<JoinRequestRecord[]>("/join-requests"),
  handleJoinRequest: (id: number, action: "approve" | "decline" | "blacklist", reason = "") =>
    request<JoinRequestRecord>(`/join-requests/${id}/handle`, {
      method: "POST",
      body: JSON.stringify({ action, reason }),
    }),

  // Blocked Words
  listWords: (q = "") => request<BlockedWord[]>(`/blocked-words${q ? `?q=${encodeURIComponent(q)}` : ""}`),
  createWord: (body: Partial<BlockedWord>) =>
    request<BlockedWord>("/blocked-words", { method: "POST", body: JSON.stringify(body) }),
  updateWord: (id: number, body: Partial<BlockedWord>) =>
    request<BlockedWord>(`/blocked-words/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteWord: (id: number) => request(`/blocked-words/${id}`, { method: "DELETE" }),
  clearWords: () => request("/blocked-words", { method: "DELETE" }),
  importWordsFile: (file: File, matchType: string, weight: number, category: string) => {
    const fd = new FormData()
    fd.append("file", file)
    fd.append("match_type", matchType)
    fd.append("weight", String(weight))
    fd.append("category", category)
    return request<TXTImportResult>("/blocked-words/import", { method: "POST", body: fd })
  },
  importWordsText: (content: string, match_type: string, weight: number, category: string) =>
    request<TXTImportResult>("/blocked-words/import", {
      method: "POST",
      body: JSON.stringify({ content, match_type, weight, category }),
    }),

  // Punishments
  getPolicy: () => request<PunishmentPolicy>("/punishments/policy"),
  updatePolicy: (body: PunishmentPolicy) =>
    request<PunishmentPolicy>("/punishments/policy", { method: "PUT", body: JSON.stringify(body) }),
  listRules: () => request<PunishmentRule[]>("/punishments/rules"),
  createRule: (body: Partial<PunishmentRule>) =>
    request<PunishmentRule>("/punishments/rules", { method: "POST", body: JSON.stringify(body) }),
  updateRule: (id: number, body: Partial<PunishmentRule>) =>
    request<PunishmentRule>(`/punishments/rules/${id}`, { method: "PUT", body: JSON.stringify(body) }),
  deleteRule: (id: number) => request(`/punishments/rules/${id}`, { method: "DELETE" }),
  listViolations: () => request<ViolationRecord[]>("/punishments/violations"),
  resetViolations: (memberOpenId: string) =>
    request(`/punishments/violations/${encodeURIComponent(memberOpenId)}`, { method: "DELETE" }),

  // Captcha
  getCaptchaConfig: () => request<{ config: CaptchaConfig; supported_modes: string[] }>("/captcha/config"),
  updateCaptchaConfig: (body: CaptchaConfig) =>
    request<CaptchaConfig>("/captcha/config", { method: "PUT", body: JSON.stringify(body) }),
  listQuestions: () => request<CaptchaQuestion[]>("/captcha/questions"),
  createQuestion: (body: Partial<CaptchaQuestion>) =>
    request<CaptchaQuestion>("/captcha/questions", { method: "POST", body: JSON.stringify(body) }),
  deleteQuestion: (id: number) => request(`/captcha/questions/${id}`, { method: "DELETE" }),
  listCaptchaSessions: () => request<CaptchaSession[]>("/captcha/sessions"),

  // Simulator
  simMessage: (body: { group_openid: string; member_openid: string; member_role: string; content: string }) =>
    request<{ ok: boolean; actions: MockAction[] }>("/simulator/message", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  simJoin: (body: { group_openid: string; member_openid: string; force_mode?: string }) =>
    request<{ ok: boolean; session: CaptchaSession; actions: MockAction[] }>("/simulator/join", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  simJoinRequest: (body: {
    group_openid: string
    member_openid: string
    username: string
    verify_message: string
  }) =>
    request<{ ok: boolean; actions: MockAction[] }>("/simulator/join-request", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  simInteraction: (body: { group_openid: string; member_openid: string; button_data: string }) =>
    request<{ ok: boolean; actions: MockAction[] }>("/simulator/interaction", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  simActions: () => request<MockAction[]>("/simulator/actions"),
  simClear: () => request("/simulator/actions", { method: "DELETE" }),
}
