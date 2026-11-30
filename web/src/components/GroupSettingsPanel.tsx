import { useEffect, useState } from "react"
import { Plus, Save, Trash2 } from "lucide-react"
import { api, type GroupAdmin, type GroupInfo } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Badge } from "@/components/ui/badge"
import { Switch } from "@/components/ui/switch"

export function GroupSettingsPanel() {
  const [group, setGroup] = useState<GroupInfo | null>(null)
  const [admins, setAdmins] = useState<GroupAdmin[]>([])
  const [newAdminId, setNewAdminId] = useState("")
  const [newAdminRole, setNewAdminRole] = useState("admin")
  const [newAdminNick, setNewAdminNick] = useState("")
  const [savedMsg, setSavedMsg] = useState("")

  async function load() {
    const res = await api.getGroup()
    setGroup(res.group)
    setAdmins(res.admins)
  }

  useEffect(() => {
    load()
  }, [])

  async function saveGroup() {
    if (!group) return
    await api.updateGroup({
      name: group.name,
      allow_no_slash: group.allow_no_slash,
      enabled: group.enabled,
    })
    setSavedMsg("群基础配置已保存")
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

  return (
    <div className="space-y-6">
      {group && (
        <Card>
          <CardHeader className="flex flex-row items-center justify-between">
            <div>
              <CardTitle className="text-base">群基础设置</CardTitle>
              <CardDescription>群 OpenID：{group.group_openid}</CardDescription>
            </div>
            <Button onPress={saveGroup}>
              <Save className="size-4" /> 保存设置
            </Button>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-1.5 max-w-md">
              <Label>群备注名称</Label>
              <Input value={group.name} onChange={(e) => setGroup({ ...group, name: e.target.value })} />
            </div>
            <div className="grid gap-3 sm:grid-cols-2 max-w-2xl">
              <div className="flex items-center justify-between rounded-lg border p-3">
                <div>
                  <Label>允许无斜线触发 panel 指令</Label>
                  <p className="text-xs text-muted-foreground">开启后同时支持 /panel 和 panel</p>
                </div>
                <Switch
                  isSelected={group.allow_no_slash}
                  onChange={(v) => setGroup({ ...group, allow_no_slash: v })}
                />
              </div>
              <div className="flex items-center justify-between rounded-lg border p-3">
                <div>
                  <Label>启用本群机器人管理</Label>
                  <p className="text-xs text-muted-foreground">关闭后暂停群管规则</p>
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
                <div className="flex items-center gap-2">
                  <span className="font-mono text-xs">{a.member_openid}</span>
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
