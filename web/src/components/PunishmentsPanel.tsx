import { useEffect, useState } from "react"
import { Plus, RotateCcw, Save, Trash2 } from "lucide-react"
import { api, type PunishmentPolicy, type PunishmentRule, type ViolationRecord } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Badge } from "@/components/ui/badge"
import { Switch } from "@/components/ui/switch"

const WINDOW_PRESETS = [
  { label: "1 小时内", value: 3600 },
  { label: "24 小时内", value: 86400 },
  { label: "7 天内", value: 604800 },
  { label: "30 天内", value: 2592000 },
  { label: "永久累计", value: 0 },
]

const MUTE_PRESETS = [
  { label: "1 分钟", value: 60 },
  { label: "10 分钟", value: 600 },
  { label: "1 小时", value: 3600 },
  { label: "1 天", value: 86400 },
]

export function PunishmentsPanel() {
  const [policy, setPolicy] = useState<PunishmentPolicy | null>(null)
  const [rules, setRules] = useState<PunishmentRule[]>([])
  const [violations, setViolations] = useState<ViolationRecord[]>([])
  const [savedMsg, setSavedMsg] = useState("")

  // New rule builder state
  const [ruleName, setRuleName] = useState("")
  const [triggerType, setTriggerType] = useState<"count" | "points">("count")
  const [threshold, setThreshold] = useState(3)
  const [action, setAction] = useState<"warn" | "mute" | "kick" | "ban">("mute")
  const [muteSeconds, setMuteSeconds] = useState(600)

  async function load() {
    const [p, r, v] = await Promise.all([api.getPolicy(), api.listRules(), api.listViolations()])
    setPolicy(p)
    setRules(r)
    setViolations(v)
  }

  useEffect(() => {
    load()
  }, [])

  async function handleSavePolicy() {
    if (!policy) return
    await api.updatePolicy(policy)
    setSavedMsg("惩罚总策略已保存")
    setTimeout(() => setSavedMsg(""), 2000)
  }

  async function handleAddRule() {
    await api.createRule({
      name: ruleName.trim() || `${triggerType === "count" ? "违规" : "累计"}${threshold}${triggerType === "count" ? "次" : "分"}执行${action}`,
      trigger_type: triggerType,
      threshold,
      action,
      mute_duration_seconds: action === "mute" ? muteSeconds : 0,
      enabled: true,
    })
    setRuleName("")
    await load()
  }

  function formatDuration(sec: number) {
    if (sec >= 86400) return `${Math.round(sec / 86400)} 天`
    if (sec >= 3600) return `${Math.round(sec / 3600)} 小时`
    if (sec >= 60) return `${Math.round(sec / 60)} 分钟`
    return `${sec} 秒`
  }

  return (
    <div className="space-y-6">
      {policy && (
        <Card>
          <CardHeader className="flex flex-row items-center justify-between">
            <div>
              <CardTitle className="text-base">违规统计与惩罚总策略</CardTitle>
              <CardDescription>自由控制滚动统计周期、撤回策略、管理员豁免与提醒模板</CardDescription>
            </div>
            <Button onPress={handleSavePolicy}>
              <Save className="size-4" /> 保存策略
            </Button>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              <div className="flex items-center justify-between rounded-lg border p-3">
                <Label>启用违规自动惩罚</Label>
                <Switch isSelected={policy.enabled} onChange={(v) => setPolicy({ ...policy, enabled: v })} />
              </div>
              <div className="flex items-center justify-between rounded-lg border p-3">
                <Label>尝试撤回违规消息</Label>
                <Switch isSelected={policy.delete_message} onChange={(v) => setPolicy({ ...policy, delete_message: v })} />
              </div>
              <div className="flex items-center justify-between rounded-lg border p-3">
                <Label>群内发送处罚通知</Label>
                <Switch isSelected={policy.notify_in_group} onChange={(v) => setPolicy({ ...policy, notify_in_group: v })} />
              </div>
              <div className="flex items-center justify-between rounded-lg border p-3">
                <Label>群主/管理员免罚</Label>
                <Switch isSelected={policy.exempt_admins} onChange={(v) => setPolicy({ ...policy, exempt_admins: v })} />
              </div>
              <div className="flex items-center justify-between rounded-lg border p-3">
                <Label>踢出后清空历史计数</Label>
                <Switch isSelected={policy.reset_after_kick} onChange={(v) => setPolicy({ ...policy, reset_after_kick: v })} />
              </div>
              <div className="space-y-1.5 rounded-lg border p-3">
                <Label className="text-xs">统计窗口期（秒，0 为永久）</Label>
                <div className="flex gap-1.5 flex-wrap">
                  {WINDOW_PRESETS.map((p) => (
                    <Button
                      key={p.value}
                      size="xs"
                      variant={policy.window_seconds === p.value ? "default" : "outline"}
                      onPress={() => setPolicy({ ...policy, window_seconds: p.value })}
                    >
                      {p.label}
                    </Button>
                  ))}
                </div>
              </div>
            </div>
            <div className="space-y-1.5">
              <Label className="text-xs">
                群内通知模板（支持变量 <code>{"{word}"}</code> <code>{"{count}"}</code> <code>{"{points}"}</code>{" "}
                <code>{"{action}"}</code>）
              </Label>
              <Input
                value={policy.custom_warn_template}
                onChange={(e) => setPolicy({ ...policy, custom_warn_template: e.target.value })}
              />
            </div>
            {savedMsg && <p className="text-xs text-primary">{savedMsg}</p>}
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle className="text-base">高自由度阶梯惩罚规则（禁言 / 踢出）</CardTitle>
          <CardDescription>
            支持按「违规次数」或「累计权重分」自由组合任意阶梯；命中多条规则时自动执行最高级别处罚
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-3 md:grid-cols-6 items-end rounded-xl border bg-muted/30 p-3">
            <div className="md:col-span-2 space-y-1">
              <Label className="text-xs">规则名称</Label>
              <Input placeholder="例如：高危词直接踢出" value={ruleName} onChange={(e) => setRuleName(e.target.value)} />
            </div>
            <div className="space-y-1">
              <Label className="text-xs">触发维度</Label>
              <select
                className="w-full h-9 rounded-lg border bg-background px-2 text-sm"
                value={triggerType}
                onChange={(e) => setTriggerType(e.target.value as "count" | "points")}
              >
                <option value="count">违规次数</option>
                <option value="points">累计权重分</option>
              </select>
            </div>
            <div className="space-y-1">
              <Label className="text-xs">阈值 (&gt;=)</Label>
              <Input type="number" min={1} value={threshold} onChange={(e) => setThreshold(Number(e.target.value) || 1)} />
            </div>
            <div className="space-y-1">
              <Label className="text-xs">执行动作</Label>
              <select
                className="w-full h-9 rounded-lg border bg-background px-2 text-sm"
                value={action}
                onChange={(e) => setAction(e.target.value as "warn" | "mute" | "kick" | "ban")}
              >
                <option value="warn">仅警告</option>
                <option value="mute">禁言</option>
                <option value="kick">踢出群聊</option>
                <option value="ban">踢出并拉黑</option>
              </select>
            </div>
            <Button onPress={handleAddRule}>
              <Plus className="size-4" /> 添加阶梯
            </Button>

            {action === "mute" && (
              <div className="md:col-span-6 flex flex-wrap items-center gap-2 pt-1">
                <Label className="text-xs">禁言时长（秒）：</Label>
                <Input
                  type="number"
                  min={10}
                  className="w-28 h-8"
                  value={muteSeconds}
                  onChange={(e) => setMuteSeconds(Number(e.target.value) || 60)}
                />
                {MUTE_PRESETS.map((m) => (
                  <Button key={m.value} size="xs" variant="outline" onPress={() => setMuteSeconds(m.value)}>
                    {m.label}
                  </Button>
                ))}
              </div>
            )}
          </div>

          <div className="divide-y rounded-lg border">
            {rules.map((r) => (
              <div key={r.id} className="flex items-center justify-between gap-3 px-3 py-2.5 text-sm">
                <div className="flex items-center gap-2.5 flex-wrap">
                  <Switch
                    isSelected={r.enabled}
                    onChange={async (val) => {
                      await api.updateRule(r.id, { ...r, enabled: val })
                      await load()
                    }}
                  />
                  <span className="font-medium">{r.name}</span>
                  <Badge variant="outline">
                    {r.trigger_type === "count" ? `累计 >= ${r.threshold} 次` : `累计 >= ${r.threshold} 分`}
                  </Badge>
                  <Badge variant={r.action === "kick" || r.action === "ban" ? "destructive" : "secondary"}>
                    {r.action === "warn" && "警告"}
                    {r.action === "mute" && `禁言 ${formatDuration(r.mute_duration_seconds)}`}
                    {r.action === "kick" && "踢出群聊"}
                    {r.action === "ban" && "踢出拉黑"}
                  </Badge>
                </div>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onPress={async () => {
                    await api.deleteRule(r.id)
                    await load()
                  }}
                >
                  <Trash2 className="size-4 text-destructive" />
                </Button>
              </div>
            ))}
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">近期违规处罚记录（{violations.length}）</CardTitle>
          <CardDescription>支持按成员一键清空违规计数</CardDescription>
        </CardHeader>
        <CardContent>
          {violations.length === 0 ? (
            <div className="text-center py-6 text-sm text-muted-foreground">暂无违规记录</div>
          ) : (
            <div className="divide-y rounded-lg border">
              {violations.map((v) => (
                <div key={v.id} className="flex items-center justify-between gap-3 px-3 py-2.5 text-xs">
                  <div className="space-y-0.5">
                    <div className="flex items-center gap-2">
                      <span className="font-mono font-medium">{v.member_openid}</span>
                      <Badge variant="outline">命中：{v.matched_word}</Badge>
                      <Badge variant="secondary">+{v.points} 分</Badge>
                      <Badge variant={v.action_taken === "kick" ? "destructive" : "default"}>{v.action_taken}</Badge>
                    </div>
                    <div className="text-muted-foreground">消息摘要：{v.message_digest}</div>
                  </div>
                  <Button
                    size="xs"
                    variant="outline"
                    onPress={async () => {
                      await api.resetViolations(v.member_openid)
                      await load()
                    }}
                  >
                    <RotateCcw className="size-3" /> 清零该成员
                  </Button>
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
