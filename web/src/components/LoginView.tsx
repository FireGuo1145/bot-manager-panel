import { useEffect, useState } from "react"
import { Bot, CheckCircle2, Copy, KeyRound, ShieldCheck, Terminal } from "lucide-react"
import { api, setAuthSession, type HealthInfo } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Badge } from "@/components/ui/badge"

interface LoginViewProps {
  health: HealthInfo | null
  onLoggedIn: (groupOpenId: string) => void
}

export function LoginView({ health, onLoggedIn }: LoginViewProps) {
  const [loginCode, setLoginCode] = useState("")
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState("")
  const [copied, setCopied] = useState(false)

  const [session, setSession] = useState<{
    session_id: number
    group_openid: string
    verify_code: string
    verify_expire_at: string
  } | null>(null)

  // Quick local simulator helper state
  const [simGroup, setSimGroup] = useState("GROUP_DEMO_10001")
  const [simAdmin, setSimAdmin] = useState("ADMIN_OPENID_001")
  const [simLog, setSimLog] = useState("")

  useEffect(() => {
    if (!session) return
    const timer = window.setInterval(async () => {
      try {
        const res = await api.authStatus(session.session_id)
        if (res.status === "verified" && res.token) {
          window.clearInterval(timer)
          setAuthSession(res.token, res.group_openid)
          onLoggedIn(res.group_openid)
        } else if (res.status === "expired") {
          window.clearInterval(timer)
          setError("校验码已过期，请重新提交登录码")
          setSession(null)
        }
      } catch {
        // ignore transient polling error
      }
    }, 2000)
    return () => window.clearInterval(timer)
  }, [session, onLoggedIn])

  async function handleSubmitLoginCode() {
    setError("")
    if (!loginCode.trim()) {
      setError("请先输入群内机器人生成的登录码")
      return
    }
    setLoading(true)
    try {
      const res = await api.submitLoginCode(loginCode.trim())
      setSession(res)
    } catch (e) {
      setError(e instanceof Error ? e.message : "提交失败")
    } finally {
      setLoading(false)
    }
  }

  async function handleCopyVerifyCmd() {
    if (!session) return
    await navigator.clipboard.writeText(`panel ${session.verify_code}`)
    setCopied(true)
    setTimeout(() => setCopied(false), 1800)
  }

  async function handleSimGenerateCode() {
    setError("")
    setSimLog("")
    try {
      const res = await api.simMessage({
        group_openid: simGroup,
        member_openid: simAdmin,
        member_role: "owner",
        content: "/panel",
      })
      const lastMsg = [...res.actions].reverse().find((a) => a.type === "message" && a.content?.includes("BM1."))
      if (lastMsg?.content) {
        const line = lastMsg.content
          .split("\n")
          .map((s) => s.trim())
          .find((s) => s.startsWith("BM1."))
        if (line) {
          setLoginCode(line)
          setSimLog("已模拟群主发送 /panel，登录码已自动填入上方输入框")
        }
      }
    } catch (e) {
      setError(e instanceof Error ? e.message : "模拟失败")
    }
  }

  async function handleSimVerifyCode() {
    if (!session) return
    setError("")
    try {
      await api.simMessage({
        group_openid: session.group_openid,
        member_openid: simAdmin,
        member_role: "admin",
        content: `panel ${session.verify_code}`,
      })
      setSimLog("已模拟管理员在群内发送校验码，正在自动进入后台...")
    } catch (e) {
      setError(e instanceof Error ? e.message : "模拟校验失败")
    }
  }

  return (
    <div className="min-h-screen bg-muted/30 flex items-center justify-center p-4">
      <div className="w-full max-w-lg space-y-4">
        <div className="flex flex-col items-center text-center space-y-2 mb-2">
          <div className="size-12 rounded-2xl bg-primary text-primary-foreground flex items-center justify-center shadow-sm">
            <Bot className="size-6" />
          </div>
          <h1 className="text-2xl font-semibold tracking-tight">QQ 官方机器人群管后台</h1>
          <p className="text-sm text-muted-foreground">
            OpenAPI v2 + WebSocket · 双重群内身份校验登录
          </p>
          {health && (
            <div className="flex flex-wrap items-center justify-center gap-2 pt-1">
              <Badge variant="secondary">DB: {health.db_driver}</Badge>
              {health.sandbox && <Badge variant="outline">QQ 沙箱环境</Badge>}
              <Badge variant={health.ws_connected ? "default" : "outline"}>
                {health.simulator ? "本地模拟调试模式" : health.ws_connected ? "WS 已连接" : "WS 连接中"}
              </Badge>
            </div>
          )}
        </div>

        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              {session ? <ShieldCheck className="size-4 text-primary" /> : <KeyRound className="size-4 text-primary" />}
              {session ? "第二步：在群内发送 6 位校验码" : "第一步：输入群内获取的登录码"}
            </CardTitle>
            <CardDescription>
              {session
                ? "请由本群群主或管理员在对应 QQ 群中 @机器人 发送下方指令以完成身份核验"
                : "请群主或管理员在 QQ 群中 @机器人 发送 /panel（或 panel）获取登录码"}
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            {!session ? (
              <>
                <div className="space-y-2">
                  <Label htmlFor="login-code">登录码（含群组签名信息）</Label>
                  <Input
                    id="login-code"
                    placeholder="BM1.eyJnIjoi..."
                    value={loginCode}
                    onChange={(e) => setLoginCode(e.target.value)}
                    onKeyDown={(e) => e.key === "Enter" && handleSubmitLoginCode()}
                  />
                </div>
                <Button className="w-full" onPress={handleSubmitLoginCode} isDisabled={loading}>
                  {loading ? "校验中..." : "生成 6 位群内校验码"}
                </Button>
              </>
            ) : (
              <div className="space-y-4">
                <div className="rounded-xl border bg-muted/50 p-5 text-center space-y-2">
                  <div className="text-xs text-muted-foreground">群标识：{session.group_openid}</div>
                  <div className="text-4xl font-mono font-bold tracking-[0.35em] text-primary">
                    {session.verify_code}
                  </div>
                  <div className="text-xs text-muted-foreground">
                    请在群内发送：<code className="px-1.5 py-0.5 rounded bg-background border">panel {session.verify_code}</code>
                  </div>
                </div>

                <div className="flex gap-2">
                  <Button variant="outline" className="flex-1" onPress={handleCopyVerifyCmd}>
                    {copied ? <CheckCircle2 className="size-4" /> : <Copy className="size-4" />}
                    {copied ? "已复制指令" : "复制校验指令"}
                  </Button>
                  <Button variant="ghost" onPress={() => setSession(null)}>
                    返回修改
                  </Button>
                </div>

                <div className="text-xs text-center text-muted-foreground animate-pulse">
                  正在等待群内管理员确认，验证通过后将自动进入后台...
                </div>
              </div>
            )}

            {error && (
              <div className="rounded-lg bg-destructive/10 text-destructive text-sm px-3 py-2">{error}</div>
            )}
          </CardContent>
        </Card>

        {health?.simulator && (
          <Card className="border-dashed">
            <CardHeader className="pb-2">
              <CardTitle className="text-sm flex items-center gap-2">
                <Terminal className="size-4" />
                本地模拟快捷登录（Mock 模式）
              </CardTitle>
              <CardDescription className="text-xs">
                当前未配置真实 QQ AppID/Secret，可直接模拟群主发送 <code>/panel</code> 与 <code>panel 校验码</code> 体验完整流程
              </CardDescription>
            </CardHeader>
            <CardContent className="space-y-3">
              <div className="grid grid-cols-2 gap-2">
                <div>
                  <Label className="text-xs">模拟群 OpenID</Label>
                  <Input value={simGroup} onChange={(e) => setSimGroup(e.target.value)} className="h-8 text-xs mt-1" />
                </div>
                <div>
                  <Label className="text-xs">模拟管理员 OpenID</Label>
                  <Input value={simAdmin} onChange={(e) => setSimAdmin(e.target.value)} className="h-8 text-xs mt-1" />
                </div>
              </div>
              <div className="flex gap-2">
                <Button size="sm" variant="secondary" onPress={handleSimGenerateCode}>
                  1. 模拟发送 /panel
                </Button>
                <Button size="sm" variant="default" isDisabled={!session} onPress={handleSimVerifyCode}>
                  2. 模拟发送校验码
                </Button>
              </div>
              {simLog && <p className="text-xs text-muted-foreground">{simLog}</p>}
            </CardContent>
          </Card>
        )}
      </div>
    </div>
  )
}
