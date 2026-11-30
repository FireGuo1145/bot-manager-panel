import { useEffect, useState } from "react"
import { Send, Trash2, UserPlus } from "lucide-react"
import { api, type MockAction } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Badge } from "@/components/ui/badge"

const TEST_MODES = [
  { key: "choice", label: "选择题" },
  { key: "alphanumeric", label: "数字字母图" },
  { key: "math", label: "算术题" },
  { key: "emoji", label: "Emoji识别" },
  { key: "color_word", label: "颜色字(Stroop)" },
  { key: "sequence", label: "顺序点击" },
  { key: "grid_target", label: "九宫格" },
]

export function SimulatorPanel({ groupOpenId }: { groupOpenId: string }) {
  const [memberId, setMemberId] = useState("NEW_MEMBER_888")
  const [role, setRole] = useState("member")
  const [content, setContent] = useState("")
  const [actions, setActions] = useState<MockAction[]>([])

  async function refresh() {
    const list = await api.simActions()
    setActions(list)
  }

  useEffect(() => {
    refresh()
  }, [])

  async function sendMsg() {
    if (!content.trim()) return
    const res = await api.simMessage({
      group_openid: groupOpenId,
      member_openid: memberId,
      member_role: role,
      content: content.trim(),
    })
    setActions(res.actions)
    setContent("")
  }

  async function triggerJoin(forceMode: string) {
    const res = await api.simJoin({
      group_openid: groupOpenId,
      member_openid: memberId,
      force_mode: forceMode,
    })
    setActions(res.actions)
  }

  async function clickCallbackButton(buttonData: string) {
    const res = await api.simInteraction({
      group_openid: groupOpenId,
      member_openid: memberId,
      button_data: buttonData,
    })
    setActions(res.actions)
  }

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <CardTitle className="text-base">本地 QQ 群交互模拟器</CardTitle>
          <CardDescription>
            直接测试所有 7 种人机验证（含真实 PNG 图片与可点击回调按钮）、屏蔽词阶梯惩罚以及 /panel 指令
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-3">
            <div className="space-y-1">
              <Label className="text-xs">模拟群成员 OpenID</Label>
              <Input value={memberId} onChange={(e) => setMemberId(e.target.value)} />
            </div>
            <div className="space-y-1">
              <Label className="text-xs">成员角色 (member_role)</Label>
              <select
                className="w-full h-9 rounded-lg border bg-background px-2 text-sm"
                value={role}
                onChange={(e) => setRole(e.target.value)}
              >
                <option value="member">普通成员 (member)</option>
                <option value="admin">管理员 (admin)</option>
                <option value="owner">群主 (owner)</option>
              </select>
            </div>
            <div className="space-y-1">
              <Label className="text-xs">模拟发送群消息（测试屏蔽词 / 验证码回复）</Label>
              <div className="flex gap-2">
                <Input
                  placeholder="输入消息内容..."
                  value={content}
                  onChange={(e) => setContent(e.target.value)}
                  onKeyDown={(e) => e.key === "Enter" && sendMsg()}
                />
                <Button onPress={sendMsg}>
                  <Send className="size-4" />
                </Button>
              </div>
            </div>
          </div>

          <div className="space-y-1.5">
            <Label className="text-xs">一键模拟新成员入群并触发指定人机验证模式：</Label>
            <div className="flex flex-wrap gap-2">
              {TEST_MODES.map((m) => (
                <Button key={m.key} size="sm" variant="outline" onPress={() => triggerJoin(m.key)}>
                  <UserPlus className="size-3.5" /> {m.label}
                </Button>
              ))}
              <Button
                size="sm"
                variant="secondary"
                onPress={async () => {
                  const res = await api.simJoinRequest({
                    group_openid: groupOpenId,
                    member_openid: memberId,
                    username: "测试申请人",
                    verify_message: "你好，我是通过朋友推荐来申请加群的！",
                  })
                  setActions(res.actions)
                }}
              >
                📩 模拟入群申请播报
              </Button>
            </div>
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader className="flex flex-row items-center justify-between">
          <div>
            <CardTitle className="text-base">机器人实时响应流（{actions.length}）</CardTitle>
            <CardDescription>点击下方渲染的 QQ 回调按钮即可直接触发 INTERACTION_CREATE 回调</CardDescription>
          </div>
          <Button
            size="sm"
            variant="ghost"
            onPress={async () => {
              await api.simClear()
              setActions([])
            }}
          >
            <Trash2 className="size-4" /> 清空记录
          </Button>
        </CardHeader>
        <CardContent className="space-y-3">
          {actions.length === 0 ? (
            <div className="text-center py-8 text-sm text-muted-foreground">暂无事件，点击上方按钮触发测试</div>
          ) : (
            [...actions].reverse().map((a) => (
              <div key={a.id} className="rounded-xl border p-3 space-y-2 text-sm bg-muted/20">
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2">
                    <Badge
                      variant={
                        a.type === "kick"
                          ? "destructive"
                          : a.type === "mute"
                            ? "secondary"
                            : a.type === "unmute"
                              ? "default"
                              : "outline"
                      }
                    >
                      {a.type}
                    </Badge>
                    {a.member_openid && <span className="font-mono text-xs">{a.member_openid}</span>}
                    {a.type === "mute" && <span className="text-xs text-muted-foreground">禁言 {a.mute_seconds} 秒</span>}
                    {a.type === "unmute" && <span className="text-xs text-primary">已解除禁言</span>}
                    {a.type === "kick" && <span className="text-xs text-destructive">已移出群聊</span>}
                  </div>
                  <span className="text-xs text-muted-foreground">{new Date(a.timestamp).toLocaleTimeString()}</span>
                </div>

                {(a.content || a.markdown) && (
                  <pre className="whitespace-pre-wrap font-sans text-sm bg-background rounded-lg border p-2.5">
                    {a.markdown || a.content}
                  </pre>
                )}

                {a.image_base64 && (
                  <img
                    src={a.image_base64}
                    alt="captcha"
                    className="rounded-lg border max-w-xs bg-white"
                  />
                )}

                {a.keyboard?.content?.rows && (
                  <div className="space-y-1.5 pt-1">
                    {a.keyboard.content.rows.map((row, rIdx) => (
                      <div key={rIdx} className="flex flex-wrap gap-1.5">
                        {row.buttons.map((btn, bIdx) => (
                          <Button
                            key={bIdx}
                            size="sm"
                            variant={btn.render_data.style === 1 ? "default" : "outline"}
                            onPress={() => clickCallbackButton(btn.action.data)}
                          >
                            {btn.render_data.label}
                          </Button>
                        ))}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            ))
          )}
        </CardContent>
      </Card>
    </div>
  )
}
