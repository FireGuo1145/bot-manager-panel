import { useEffect, useState } from "react"
import { BellRing, Check, Plus, Save, Trash2, X } from "lucide-react"
import { api, type GroupAdmin, type GroupInfo, type JoinRequestRecord } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Badge } from "@/components/ui/badge"
import { Switch } from "@/components/ui/switch"

export function GroupSettingsPanel() {
  const [group, setGroup] = useState<GroupInfo | null>(null)
  const [admins, setAdmins] = useState<GroupAdmin[]>([])
  const [joinRequests, setJoinRequests] = useState<JoinRequestRecord[]>([])
  const [newAdminId, setNewAdminId] = useState("")
  const [newAdminRole, setNewAdminRole] = useState("admin")
  const [newAdminNick, setNewAdminNick] = useState("")
  const [savedMsg, setSavedMsg] = useState("")
  const [actionErr, setActionErr] = useState("")

  async function load() {
    const [res, jrs] = await Promise.all([api.getGroup(), api.listJoinRequests()])
    setGroup(res.group)
    setAdmins(res.admins)
    setJoinRequests(jrs)
  }

  useEffect(() => {
    load()
  }, [])

  async function saveGroup() {
    if (!group) return
    await api.updateGroup({
      name: group.name,
      allow_no_slash: group.allow_no_slash,
      join_broadcast_enabled: group.join_broadcast_enabled,
      join_reject_reason: group.join_reject_reason,
      enabled: group.enabled,
    })
    setSavedMsg("群设置已保存")
    setTimeout(() => setSavedMsg(""), 2000)
  }

  async function addAdmin() {
    if (!newAdminId.trim()) return
    await api.addAdmin({
      member_openid: newAdminId.trim(),
      role: newAdminRole,
      nickname: newAdminNick.trim(),
    })
    setNewAdminId("")
    setNewAdminNick("")
    await load()
  }

  async function decideRequest(id: number, action: "approve" | "decline" | "blacklist") {
    setActionErr("")
    try {
      await api.handleJoinRequest(id, action)
      await load()
    } catch (e) {
      setActionErr(e instanceof Error ? e.message : "审批失败")
    }
  }

  return (
    <div className="space-y-6">
      {group && (
        <Card>
          <CardHeader className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
            <div>
              <CardTitle className="text-base">群基础设置与进群播报</CardTitle>
              <CardDescription className="break-all">群 OpenID：{group.group_openid}</CardDescription>
            </div>
            <Button onPress={saveGroup}>
              <Save className="size-4" /> 保存设置
            </Button>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-1.5">
                <Label>群备注名称</Label>
                <Input value={group.name} onChange={(e) => setGroup({ ...group, name: e.target.value })} />
              </div>
              <div className="space-y-1.5">
                <Label>拒绝入群默认理由</Label>
                <Input
                  placeholder="管理员已拒绝您的加群申请"
                  value={group.join_reject_reason}
                  onChange={(e) => setGroup({ ...group, join_reject_reason: e.target.value })}
                />
              </div>
            </div>

            <div className="grid gap-3 sm:grid-cols-3">
              <div className="flex items-center justify-between gap-3 rounded-lg border p-3">
                <div>
                  <Label className="flex items-center gap-1.5">
                    <BellRing className="size-3.5 text-primary" /> 开启进群申请播报
                  </Label>
                  <p className="text-xs text-muted-foreground mt-0.5">
                    有人申请加群时播报申请消息，并附带管理员回调审批按钮（同意/拒绝/拉黑）
                  </p>
                </div>
                <Switch
                  isSelected={group.join_broadcast_enabled}
                  onChange={(v) => setGroup({ ...group, join_broadcast_enabled: v })}
                />
              </div>
              <div className="flex items-center justify-between gap-3 rounded-lg border p-3">
                <div>
                  <Label>允许无斜线触发 panel</Label>
                  <p className="text-xs text-muted-foreground mt-0.5">开启后同时支持 /panel 和 panel</p>
                </div>
                <Switch
                  isSelected={group.allow_no_slash}
                  onChange={(v) => setGroup({ ...group, allow_no_slash: v })}
                />
              </div>
              <div className="flex items-center justify-between gap-3 rounded-lg border p-3">
                <div>
                  <Label>启用本群机器人管理</Label>
                  <p className="text-xs text-muted-foreground mt-0.5">关闭后暂停群管规则</p>
                </div>
                <Switch isSelected={group.enabled} onChange={(v) => setGroup({ ...group, enabled: v })} />
              </div>
            </div>
            {savedMsg && <p className="text-xs text-primary">{savedMsg}</p>}
          </CardContent>
        </Card>
      )}

      <Card>
        <CardHeader>
          <CardTitle className="text-base">近期入群申请记录（{joinRequests.length}）</CardTitle>
          <CardDescription>管理员可在 QQ 群内直接点回调按钮审批，也可在此面板一键同意或拒绝</CardDescription>
        </CardHeader>
        <CardContent className="space-y-3">
          {actionErr && <div className="rounded-lg bg-destructive/10 text-destructive text-xs px-3 py-2">{actionErr}</div>}
          {joinRequests.length === 0 ? (
            <div className="text-center py-6 text-sm text-muted-foreground">暂无入群申请记录</div>
          ) : (
            <div className="divide-y rounded-lg border">
              {joinRequests.map((jr) => (
                <div key={jr.id} className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2 p-3 text-sm">
                  <div className="space-y-1 min-w-0">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-medium">{jr.username || jr.member_openid}</span>
                      <Badge
                        variant={
                          jr.status === "approved"
                            ? "default"
                            : jr.status === "declined"
                              ? "destructive"
                              : "secondary"
                        }
                      >
                        {jr.status === "pending" ? "待审批" : jr.status === "approved" ? "已同意" : "已拒绝"}
                      </Badge>
                      <span className="text-xs text-muted-foreground font-mono">{jr.member_openid}</span>
                    </div>
                    <p className="text-xs text-muted-foreground">申请信息：{jr.verify_message}</p>
                  </div>
                  {jr.status === "pending" && (
                    <div className="flex items-center gap-1.5 shrink-0">
                      <Button size="xs" onPress={() => decideRequest(jr.id, "approve")}>
                        <Check className="size-3.5" /> 同意
                      </Button>
                      <Button size="xs" variant="outline" onPress={() => decideRequest(jr.id, "decline")}>
                        <X className="size-3.5" /> 拒绝
                      </Button>
                      <Button size="xs" variant="destructive" onPress={() => decideRequest(jr.id, "blacklist")}>
                        拉黑
                      </Button>
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle className="text-base">群主 / 管理员缓存与白名单（{admins.length}）</CardTitle>
          <CardDescription>
            机器人优先自动读取 QQ v2 接口的 <code>member_role</code>（owner/admin），也可在此手动维护白名单
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-2 sm:grid-cols-4 items-end">
            <div className="space-y-1">
              <Label className="text-xs">成员 OpenID</Label>
              <Input placeholder="member_openid" value={newAdminId} onChange={(e) => setNewAdminId(e.target.value)} />
            </div>
            <div className="space-y-1">
              <Label className="text-xs">角色</Label>
              <select
                className="w-full h-9 rounded-lg border bg-background px-2 text-sm"
                value={newAdminRole}
                onChange={(e) => setNewAdminRole(e.target.value)}
              >
                <option value="admin">管理员 (admin)</option>
                <option value="owner">群主 (owner)</option>
              </select>
            </div>
            <div className="space-y-1">
              <Label className="text-xs">备注昵称</Label>
              <Input placeholder="可选" value={newAdminNick} onChange={(e) => setNewAdminNick(e.target.value)} />
            </div>
            <Button onPress={addAdmin}>
              <Plus className="size-4" /> 添加管理员
            </Button>
          </div>

          <div className="divide-y rounded-lg border">
            {admins.map((a) => (
              <div key={a.id} className="flex items-center justify-between px-3 py-2 text-sm">
                <div className="flex items-center gap-2 min-w-0">
                  <span className="font-mono text-xs truncate">{a.member_openid}</span>
                  <Badge variant={a.role === "owner" ? "default" : "secondary"}>{a.role}</Badge>
                  {a.nickname && <span className="text-muted-foreground text-xs">{a.nickname}</span>}
                </div>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  onPress={async () => {
                    await api.deleteAdmin(a.id)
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
    </div>
  )
}
