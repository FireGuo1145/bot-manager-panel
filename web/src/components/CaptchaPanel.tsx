import { useEffect, useState } from "react"
import { Plus, Save, ShieldAlert, Trash2 } from "lucide-react"
import { api, type CaptchaConfig, type CaptchaQuestion, type CaptchaSession } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Badge } from "@/components/ui/badge"
import { Switch } from "@/components/ui/switch"

const CAPTCHA_MODE_META: Record<string, { label: string; desc: string }> = {
  choice: { label: "自定义选择题", desc: "群题库抽题，回调按钮点选，答对解禁答错踢出" },
  alphanumeric: { label: "数字字母验证码", desc: "动态生成干扰线 PNG 图片，群内回复 + 回调换一张" },
  math: { label: "动态算术计算", desc: "随机加减乘运算，4 选 1 回调按钮" },
  emoji: { label: "Emoji 图形识别", desc: "按提示点选指定图形回调按钮" },
  color_word: { label: "颜色文字辨别 (Stroop)", desc: "彩色冲突文字图片，辨别字体颜色，极强防 OCR" },
  sequence: { label: "顺序点击验证", desc: "多步回调按钮状态机，按指定顺序依次点击" },
  grid_target: { label: "九宫格目标点选", desc: "3×3 回调按钮矩阵，精准点选 ★ 目标格" },
  random: { label: "随机混合模式", desc: "从下方勾选的多种模式池中每次入群随机抽取" },
}

const CONCRETE_MODES = ["choice", "alphanumeric", "math", "emoji", "color_word", "sequence", "grid_target"]

export function CaptchaPanel() {
  const [cfg, setCfg] = useState<CaptchaConfig | null>(null)
  const [questions, setQuestions] = useState<CaptchaQuestion[]>([])
  const [sessions, setSessions] = useState<CaptchaSession[]>([])
  const [savedMsg, setSavedMsg] = useState("")

  // New question state
  const [prompt, setPrompt] = useState("")
  const [optInputs, setOptInputs] = useState(["", "", "", ""])
  const [correctIdx, setCorrectIdx] = useState(0)

  async function load() {
    const [c, q, s] = await Promise.all([api.getCaptchaConfig(), api.listQuestions(), api.listCaptchaSessions()])
    setCfg(c.config)
    setQuestions(q)
    setSessions(s)
  }

  useEffect(() => {
    load()
  }, [])

  async function handleSaveConfig() {
    if (!cfg) return
    await api.updateCaptchaConfig(cfg)
    setSavedMsg("人机验证配置已保存")
    setTimeout(() => setSavedMsg(""), 2000)
  }

  function togglePoolMode(mode: string) {
    if (!cfg) return
    const current = new Set(cfg.enabled_modes.split(",").filter(Boolean))
    if (current.has(mode)) {
      if (current.size <= 1) return
      current.delete(mode)
    } else {
      current.add(mode)
    }
    setCfg({ ...cfg, enabled_modes: Array.from(current).join(",") })
  }

  async function handleAddQuestion() {
    const opts = optInputs.map((s) => s.trim()).filter(Boolean)
    if (!prompt.trim() || opts.length < 2) return
    await api.createQuestion({
      prompt: prompt.trim(),
      options_json: JSON.stringify(opts),
      correct_index: Math.min(correctIdx, opts.length - 1),
      enabled: true,
    })
    setPrompt("")
    setOptInputs(["", "", "", ""])
    setCorrectIdx(0)
    await load()
  }

  return (
    <div className="space-y-6">
      {cfg && (
        <Card>
          <CardHeader className="flex flex-row items-center justify-between">
            <div>
              <CardTitle className="text-base flex items-center gap-2">
                <ShieldAlert className="size-4 text-primary" />
                人机验证配置（支持 7 种验证 + 随机混合）
              </CardTitle>
              <CardDescription>支持入群先禁言、回调按钮交互、答对自动解除禁言、答错或超时自动踢出</CardDescription>
            </div>
            <Button onPress={handleSaveConfig}>
              <Save className="size-4" /> 保存配置
            </Button>
          </CardHeader>
          <CardContent className="space-y-5">
            <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <div className="flex items-center justify-between rounded-lg border p-3">
                <Label>启用入群人机验证</Label>
                <Switch isSelected={cfg.enabled} onChange={(v) => setCfg({ ...cfg, enabled: v })} />
              </div>
              <div className="flex items-center justify-between rounded-lg border p-3">
                <Label>入群立即禁言（验证后解禁）</Label>
                <Switch isSelected={cfg.mute_on_join} onChange={(v) => setCfg({ ...cfg, mute_on_join: v })} />
              </div>
              <div className="space-y-1 rounded-lg border p-3">
                <Label className="text-xs">验证超时（秒）</Label>
                <Input
                  type="number"
                  min={30}
                  className="h-8"
                  value={cfg.timeout_seconds}
                  onChange={(e) => setCfg({ ...cfg, timeout_seconds: Number(e.target.value) || 180 })}
                />
              </div>
              <div className="space-y-1 rounded-lg border p-3">
                <Label className="text-xs">允许最大尝试次数</Label>
                <Input
                  type="number"
                  min={1}
                  max={5}
                  className="h-8"
                  value={cfg.max_attempts}
                  onChange={(e) => setCfg({ ...cfg, max_attempts: Number(e.target.value) || 1 })}
                />
              </div>
            </div>

            <div className="space-y-2">
              <Label>选择人机验证模式</Label>
              <div className="grid gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
                {Object.entries(CAPTCHA_MODE_META).map(([key, meta]) => {
                  const selected = cfg.mode === key
                  return (
                    <button
                      key={key}
                      type="button"
                      onClick={() => setCfg({ ...cfg, mode: key })}
                      className={`text-left rounded-xl border p-3 transition-all ${
                        selected ? "border-primary bg-primary/5 ring-2 ring-primary/20" : "hover:bg-muted/50"
                      }`}
                    >
                      <div className="font-medium text-sm flex items-center justify-between">
                        {meta.label}
                        {selected && <Badge>当前</Badge>}
                      </div>
                      <p className="text-xs text-muted-foreground mt-1">{meta.desc}</p>
                    </button>
                  )
                })}
              </div>
            </div>

            {cfg.mode === "random" && (
              <div className="rounded-xl border bg-muted/30 p-3 space-y-2">
                <Label className="text-xs">随机池启用的验证种类（至少勾选 1 种）</Label>
                <div className="flex flex-wrap gap-2">
                  {CONCRETE_MODES.map((m) => {
                    const active = cfg.enabled_modes.split(",").includes(m)
                    return (
                      <Button key={m} size="xs" variant={active ? "default" : "outline"} onPress={() => togglePoolMode(m)}>
                        {CAPTCHA_MODE_META[m].label}
                      </Button>
                    )
                  })}
                </div>
              </div>
            )}

            <div className="grid gap-3 sm:grid-cols-3">
              <div className="space-y-1">
                <Label className="text-xs">验证失败动作</Label>
                <select
                  className="w-full h-9 rounded-lg border bg-background px-2 text-sm"
                  value={cfg.fail_action}
                  onChange={(e) => setCfg({ ...cfg, fail_action: e.target.value as CaptchaConfig["fail_action"] })}
                >
                  <option value="kick">踢出群聊</option>
                  <option value="keep_muted">保持禁言</option>
                  <option value="none">仅提示不处理</option>
                </select>
              </div>
              <div className="space-y-1">
                <Label className="text-xs">超时未验证动作</Label>
                <select
                  className="w-full h-9 rounded-lg border bg-background px-2 text-sm"
                  value={cfg.timeout_action}
                  onChange={(e) => setCfg({ ...cfg, timeout_action: e.target.value as CaptchaConfig["timeout_action"] })}
                >
                  <option value="kick">自动踢出群聊</option>
                  <option value="keep_muted">保持禁言</option>
                  <option value="none">仅标记超时</option>
                </select>
              </div>
              <div className="space-y-1">
                <Label className="text-xs">数字字母验证码长度（4~8）</Label>
                <Input
                  type="number"
                  min={4}
                  max={8}
                  value={cfg.code_length}
                  onChange={(e) => setCfg({ ...cfg, code_length: Number(e.target.value) || 4 })}
                />
              </div>
            </div>

            <div className="grid gap-3 md:grid-cols-3">
              <div className="space-y-1">
                <Label className="text-xs">入群欢迎提示语</Label>
                <Input value={cfg.welcome_message} onChange={(e) => setCfg({ ...cfg, welcome_message: e.target.value })} />
              </div>
              <div className="space-y-1">
                <Label className="text-xs">验证通过提示语</Label>
                <Input value={cfg.pass_message} onChange={(e) => setCfg({ ...cfg, pass_message: e.target.value })} />
              </div>
              <div className="space-y-1">
                <Label className="text-xs">验证失败提示语</Label>
                <Input value={cfg.fail_message} onChange={(e) => setCfg({ ...cfg, fail_message: e.target.value })} />
              </div>
            </div>
            {savedMsg && <p className="text-xs text-primary">{savedMsg}</p>}
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle className="text-base">选择题自定义题库（{questions.length}）</CardTitle>
          <CardDescription>当选择「自定义选择题」或随机池命中选择题时，将从本题库随机抽题并生成回调按钮</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="rounded-xl border bg-muted/30 p-3 space-y-3">
            <div className="space-y-1">
              <Label className="text-xs">题目内容</Label>
              <Input placeholder="例如：本群禁止以下哪种行为？" value={prompt} onChange={(e) => setPrompt(e.target.value)} />
            </div>
            <div className="grid gap-2 sm:grid-cols-2">
              {optInputs.map((val, idx) => (
                <div key={idx} className="flex items-center gap-2">
                  <Button
                    size="xs"
                    variant={correctIdx === idx ? "default" : "outline"}
                    onPress={() => setCorrectIdx(idx)}
                  >
                    {String.fromCharCode(65 + idx)} {correctIdx === idx ? "✓" : ""}
                  </Button>
                  <Input
                    placeholder={`选项 ${String.fromCharCode(65 + idx)}`}
                    value={val}
                    onChange={(e) => {
                      const next = [...optInputs]
                      next[idx] = e.target.value
                      setOptInputs(next)
                    }}
                  />
                </div>
              ))}
            </div>
            <Button size="sm" onPress={handleAddQuestion}>
              <Plus className="size-4" /> 添加选择题
            </Button>
          </div>

          {questions.length > 0 && (
            <div className="divide-y rounded-lg border">
              {questions.map((q) => {
                let opts: string[] = []
                try {
                  opts = JSON.parse(q.options_json)
                } catch {
                  opts = []
                }
                return (
                  <div key={q.id} className="flex items-start justify-between gap-3 p-3 text-sm">
                    <div className="space-y-1">
                      <div className="font-medium">{q.prompt}</div>
                      <div className="flex flex-wrap gap-1.5">
                        {opts.map((o, idx) => (
                          <Badge key={idx} variant={idx === q.correct_index ? "default" : "outline"}>
                            {String.fromCharCode(65 + idx)}. {o}
                          </Badge>
                        ))}
                      </div>
                    </div>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      onPress={async () => {
                        await api.deleteQuestion(q.id)
                        await load()
                      }}
                    >
                      <Trash2 className="size-4 text-destructive" />
                    </Button>
                  </div>
                )
              })}
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">近期人机验证会话（{sessions.length}）</CardTitle>
        </CardHeader>
        <CardContent>
          {sessions.length === 0 ? (
            <div className="text-center py-6 text-sm text-muted-foreground">暂无验证记录</div>
          ) : (
            <div className="divide-y rounded-lg border">
              {sessions.map((s) => (
                <div key={s.id} className="flex items-center justify-between gap-3 px-3 py-2 text-xs">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-mono font-medium">{s.member_openid}</span>
                    <Badge variant="outline">{CAPTCHA_MODE_META[s.mode]?.label || s.mode}</Badge>
                    <Badge
                      variant={
                        s.status === "passed" ? "default" : s.status === "pending" ? "secondary" : "destructive"
                      }
                    >
                      {s.status}
                    </Badge>
                    <span className="text-muted-foreground">{s.prompt_text}</span>
                  </div>
                  <span className="text-muted-foreground shrink-0">
                    尝试 {s.attempts}/{s.max_attempts}
                  </span>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
