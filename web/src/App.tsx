import { useEffect, useState } from "react"
import {
  Bot,
  Filter,
  Gavel,
  LayoutDashboard,
  LogOut,
  Menu,
  Settings,
  ShieldCheck,
  Terminal,
  X,
} from "lucide-react"
import {
  api,
  clearAuthSession,
  getAuthToken,
  getSavedGroup,
  type DashboardStats,
  type HealthInfo,
} from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { Separator } from "@/components/ui/separator"
import { LoginView } from "@/components/LoginView"
import { BlockedWordsPanel } from "@/components/BlockedWordsPanel"
import { PunishmentsPanel } from "@/components/PunishmentsPanel"
import { CaptchaPanel } from "@/components/CaptchaPanel"
import { SimulatorPanel } from "@/components/SimulatorPanel"
import { GroupSettingsPanel } from "@/components/GroupSettingsPanel"

type TabKey = "overview" | "words" | "punishments" | "captcha" | "group" | "simulator"

export function App() {
  const [health, setHealth] = useState<HealthInfo | null>(null)
  const [groupOpenId, setGroupOpenId] = useState<string | null>(() =>
    getAuthToken() ? getSavedGroup() : null
  )
  const [tab, setTab] = useState<TabKey>("overview")
  const [stats, setStats] = useState<DashboardStats | null>(null)
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false)

  useEffect(() => {
    api.health().then(setHealth).catch(() => {})
  }, [])

  useEffect(() => {
    if (!groupOpenId) return
    api
      .stats()
      .then(setStats)
      .catch(() => {
        clearAuthSession()
        setGroupOpenId(null)
      })
  }, [groupOpenId, tab])

  // Lock body scroll when mobile drawer is open
  useEffect(() => {
    if (!mobileMenuOpen) return
    const prev = document.body.style.overflow
    document.body.style.overflow = "hidden"
    return () => {
      document.body.style.overflow = prev
    }
  }, [mobileMenuOpen])

  if (!groupOpenId) {
    return <LoginView health={health} onLoggedIn={(gid) => setGroupOpenId(gid)} />
  }

  const navItems: { key: TabKey; label: string; shortLabel: string; icon: typeof LayoutDashboard }[] = [
    { key: "overview", label: "总览仪表盘", shortLabel: "总览", icon: LayoutDashboard },
    { key: "words", label: "屏蔽词与导入", shortLabel: "屏蔽词", icon: Filter },
    { key: "punishments", label: "阶梯惩罚规则", shortLabel: "惩罚", icon: Gavel },
    { key: "captcha", label: "人机验证 (7+1)", shortLabel: "验证", icon: ShieldCheck },
    { key: "group", label: "群基础设置", shortLabel: "设置", icon: Settings },
    ...(health?.simulator
      ? [{ key: "simulator" as TabKey, label: "本地交互模拟器", shortLabel: "模拟", icon: Terminal }]
      : []),
  ]

  const currentNav = navItems.find((i) => i.key === tab) || navItems[0]

  function handleSelectTab(next: TabKey) {
    setTab(next)
    setMobileMenuOpen(false)
    window.scrollTo({ top: 0, behavior: "smooth" })
  }

  function handleLogout() {
    clearAuthSession()
    setMobileMenuOpen(false)
    setGroupOpenId(null)
  }

  const sidebarContent = (
    <div className="flex h-full flex-col justify-between gap-4">
      <div className="space-y-4">
        <div className="flex items-center justify-between gap-2 px-1">
          <div className="flex items-center gap-2.5 min-w-0">
            <div className="size-9 shrink-0 rounded-xl bg-primary text-primary-foreground flex items-center justify-center">
              <Bot className="size-5" />
            </div>
            <div className="min-w-0">
              <div className="font-semibold text-sm truncate">QQ Bot 管理端</div>
              <div className="text-xs text-muted-foreground font-mono truncate">{groupOpenId}</div>
            </div>
          </div>
          <Button
            variant="ghost"
            size="icon-sm"
            className="md:hidden shrink-0"
            onPress={() => setMobileMenuOpen(false)}
          >
            <X className="size-4" />
          </Button>
        </div>

        <Separator />

        <nav className="space-y-1">
          {navItems.map((item) => {
            const Icon = item.icon
            const active = tab === item.key
            return (
              <button
                key={item.key}
                type="button"
                onClick={() => handleSelectTab(item.key)}
                className={`w-full flex items-center gap-2.5 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${
                  active
                    ? "bg-primary text-primary-foreground shadow-xs"
                    : "text-muted-foreground hover:bg-muted hover:text-foreground"
                }`}
              >
                <Icon className="size-4 shrink-0" />
                <span className="truncate">{item.label}</span>
              </button>
            )
          })}
        </nav>
      </div>

      <div className="space-y-2 pt-3 border-t">
        {health && (
          <div className="flex flex-wrap gap-1.5 px-1">
            <Badge variant="outline" className="text-[11px]">
              DB: {health.db_driver}
            </Badge>
            {health.sandbox && (
              <Badge variant="outline" className="text-[11px]">
                沙箱环境
              </Badge>
            )}
            <Badge variant={health.ws_connected ? "default" : "secondary"} className="text-[11px]">
              {health.simulator ? "Mock 模拟器" : health.ws_connected ? "WS 在线" : "WS 离线"}
            </Badge>
          </div>
        )}
        <Button
          variant="ghost"
          className="w-full justify-start text-muted-foreground"
          onPress={handleLogout}
        >
          <LogOut className="size-4" /> 退出当前群登录
        </Button>
      </div>
    </div>
  )

  return (
    <div className="min-h-screen bg-muted/20 flex flex-col md:flex-row">
      {/* Mobile sticky top bar */}
      <header className="sticky top-0 z-30 flex items-center justify-between gap-3 border-b bg-background/95 backdrop-blur px-4 h-14 md:hidden">
        <div className="flex items-center gap-2.5 min-w-0">
          <Button variant="ghost" size="icon-sm" onPress={() => setMobileMenuOpen(true)}>
            <Menu className="size-5" />
          </Button>
          <div className="min-w-0">
            <div className="font-semibold text-sm truncate">{currentNav.label}</div>
            <div className="text-[11px] text-muted-foreground font-mono truncate">{groupOpenId}</div>
          </div>
        </div>
        {health && (
          <Badge variant={health.sandbox ? "outline" : "secondary"} className="text-[11px] shrink-0">
            {health.sandbox ? "沙箱" : health.simulator ? "Mock" : health.ws_connected ? "在线" : "离线"}
          </Badge>
        )}
      </header>

      {/* Mobile slide-over drawer */}
      {mobileMenuOpen && (
        <div className="fixed inset-0 z-50 md:hidden">
          <div
            className="fixed inset-0 bg-black/45 backdrop-blur-[1px]"
            onClick={() => setMobileMenuOpen(false)}
          />
          <aside className="fixed inset-y-0 left-0 w-72 max-w-[82vw] bg-background border-r p-4 shadow-xl overflow-y-auto">
            {sidebarContent}
          </aside>
        </div>
      )}

      {/* Desktop locked (non-scrolling) sidebar */}
      <aside className="hidden md:flex md:flex-col md:sticky md:top-0 md:h-screen md:w-64 md:shrink-0 border-r bg-background p-4 overflow-hidden">
        {sidebarContent}
      </aside>

      {/* Main scrollable content area */}
      <main className="flex-1 min-w-0 px-4 py-5 pb-20 md:p-8 md:pb-8 max-w-6xl w-full mx-auto space-y-6">
        {tab === "overview" && (
          <div className="space-y-6">
            <div>
              <h2 className="text-xl font-semibold tracking-tight">群管运行总览</h2>
              <p className="text-sm text-muted-foreground break-all">当前管理群组：{groupOpenId}</p>
            </div>

            <div className="grid gap-3 sm:gap-4 grid-cols-2 lg:grid-cols-4">
              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>已配置屏蔽词</CardDescription>
                  <CardTitle className="text-2xl sm:text-3xl">{stats?.blocked_words ?? 0}</CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-muted-foreground">支持一键 .txt 导入与正则匹配</CardContent>
              </Card>
              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>生效阶梯规则</CardDescription>
                  <CardTitle className="text-2xl sm:text-3xl">{stats?.active_rules ?? 0}</CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-muted-foreground">按次数或权重分自动警告/禁言/踢出</CardContent>
              </Card>
              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>24 小时拦截</CardDescription>
                  <CardTitle className="text-2xl sm:text-3xl">{stats?.violations_24h ?? 0}</CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-muted-foreground">滚动窗口期自动计次</CardContent>
              </Card>
              <Card>
                <CardHeader className="pb-2">
                  <CardDescription>验证通过 / 失败</CardDescription>
                  <CardTitle className="text-2xl sm:text-3xl">
                    {stats?.captcha_passed ?? 0} / {stats?.captcha_failed ?? 0}
                  </CardTitle>
                </CardHeader>
                <CardContent className="text-xs text-muted-foreground">
                  进行中：{stats?.captcha_pending ?? 0}（7 种模式 + 随机池）
                </CardContent>
              </Card>
            </div>

            <Card>
              <CardHeader>
                <CardTitle className="text-base">快速入口</CardTitle>
                <CardDescription>直接跳转配置屏蔽词、阶梯惩罚或 7 种入群人机验证</CardDescription>
              </CardHeader>
              <CardContent className="flex flex-wrap gap-2">
                <Button onPress={() => handleSelectTab("words")}>导入屏蔽词 .txt</Button>
                <Button variant="outline" onPress={() => handleSelectTab("punishments")}>
                  编排禁言/踢出阶梯
                </Button>
                <Button variant="outline" onPress={() => handleSelectTab("captcha")}>
                  配置人机验证模式
                </Button>
                {health?.simulator && (
                  <Button variant="secondary" onPress={() => handleSelectTab("simulator")}>
                    打开本地交互模拟器测试
                  </Button>
                )}
              </CardContent>
            </Card>
          </div>
        )}

        {tab === "words" && <BlockedWordsPanel />}
        {tab === "punishments" && <PunishmentsPanel />}
        {tab === "captcha" && <CaptchaPanel />}
        {tab === "group" && <GroupSettingsPanel />}
        {tab === "simulator" && <SimulatorPanel groupOpenId={groupOpenId} />}
      </main>

      {/* Mobile bottom quick navigation bar */}
      <nav className="fixed bottom-0 inset-x-0 z-30 flex items-center justify-around border-t bg-background/95 backdrop-blur h-14 px-1 md:hidden">
        {navItems.slice(0, 5).map((item) => {
          const Icon = item.icon
          const active = tab === item.key
          return (
            <button
              key={item.key}
              type="button"
              onClick={() => handleSelectTab(item.key)}
              className={`flex flex-col items-center justify-center gap-0.5 flex-1 h-full text-[11px] font-medium transition-colors ${
                active ? "text-primary" : "text-muted-foreground"
              }`}
            >
              <Icon className="size-4" />
              <span>{item.shortLabel}</span>
            </button>
          )
        })}
      </nav>
    </div>
  )
}

export default App
