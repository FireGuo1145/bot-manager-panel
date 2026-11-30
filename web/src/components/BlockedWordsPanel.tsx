import { useEffect, useRef, useState } from "react"
import { Download, Plus, Search, Trash2, Upload } from "lucide-react"
import { api, getAuthToken, type BlockedWord, type TXTImportResult } from "@/lib/api"
import { Button } from "@/components/ui/button"
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Badge } from "@/components/ui/badge"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"

export function BlockedWordsPanel() {
  const [words, setWords] = useState<BlockedWord[]>([])
  const [search, setSearch] = useState("")
  const [newWord, setNewWord] = useState("")
  const [matchType, setMatchType] = useState<"contains" | "exact" | "regex">("contains")
  const [weight, setWeight] = useState(1)
  const [category, setCategory] = useState("")

  const [bulkText, setBulkText] = useState("")
  const [importRes, setImportRes] = useState<TXTImportResult | null>(null)
  const [error, setError] = useState("")
  const fileRef = useRef<HTMLInputElement | null>(null)

  async function load(q = search) {
    try {
      const list = await api.listWords(q)
      setWords(list)
    } catch (e) {
      setError(e instanceof Error ? e.message : "加载失败")
    }
  }

  useEffect(() => {
    load("")
  }, [])

  async function handleAdd() {
    setError("")
    if (!newWord.trim()) return
    try {
      await api.createWord({ word: newWord.trim(), match_type: matchType, weight, category })
      setNewWord("")
      await load()
    } catch (e) {
      setError(e instanceof Error ? e.message : "添加失败")
    }
  }

  async function handleFileUpload(file: File | undefined) {
    if (!file) return
    setError("")
    try {
      const res = await api.importWordsFile(file, matchType, weight, category)
      setImportRes(res)
      await load()
    } catch (e) {
      setError(e instanceof Error ? e.message : "导入失败")
    }
  }

  async function handleBulkImport() {
    if (!bulkText.trim()) return
    setError("")
    try {
      const res = await api.importWordsText(bulkText, matchType, weight, category)
      setImportRes(res)
      setBulkText("")
      await load()
    } catch (e) {
      setError(e instanceof Error ? e.message : "批量导入失败")
    }
  }

  async function handleExportTXT() {
    const token = getAuthToken()
    const res = await fetch("/api/v1/blocked-words/export", {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    })
    const blob = await res.blob()
    const url = URL.createObjectURL(blob)
    const a = document.createElement("a")
    a.href = url
    a.download = "blocked-words.txt"
    a.click()
    URL.revokeObjectURL(url)
  }

  async function handleToggle(w: BlockedWord, enabled: boolean) {
    await api.updateWord(w.id, { enabled })
    await load()
  }

  async function handleDelete(id: number) {
    await api.deleteWord(id)
    await load()
  }

  return (
    <div className="space-y-6">
      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">添加屏蔽词</CardTitle>
            <CardDescription>支持包含匹配、精确匹配和正则表达式，可按高危程度设置违规权重分</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <div className="space-y-1.5">
              <Label>屏蔽词 / 正则表达式</Label>
              <Input
                placeholder="例如：代开发票 或 ^广告.*$"
                value={newWord}
                onChange={(e) => setNewWord(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && handleAdd()}
              />
            </div>
            <div className="grid grid-cols-3 gap-2">
              <div className="space-y-1">
                <Label className="text-xs">匹配模式</Label>
                <select
                  className="w-full h-9 rounded-lg border bg-background px-2 text-sm"
                  value={matchType}
                  onChange={(e) => setMatchType(e.target.value as "contains" | "exact" | "regex")}
                >
                  <option value="contains">包含匹配</option>
                  <option value="exact">精确匹配</option>
                  <option value="regex">正则匹配</option>
                </select>
              </div>
              <div className="space-y-1">
                <Label className="text-xs">违规权重分</Label>
                <Input
                  type="number"
                  min={1}
                  value={weight}
                  onChange={(e) => setWeight(Math.max(1, Number(e.target.value) || 1))}
                />
              </div>
              <div className="space-y-1">
                <Label className="text-xs">分类标签</Label>
                <Input placeholder="广告/辱骂" value={category} onChange={(e) => setCategory(e.target.value)} />
              </div>
            </div>
            <Button onPress={handleAdd}>
              <Plus className="size-4" /> 添加屏蔽词
            </Button>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle className="text-base">一键 .txt 导入 / 导出</CardTitle>
            <CardDescription>
              每行一个词（忽略空行与 <code>#</code> 注释），支持扩展语法 <code>词|权重|模式|分类</code>
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-3">
            <input
              ref={fileRef}
              type="file"
              accept=".txt,text/plain"
              className="hidden"
              onChange={(e) => handleFileUpload(e.target.files?.[0])}
            />
            <div className="flex flex-wrap gap-2">
              <Button onPress={() => fileRef.current?.click()}>
                <Upload className="size-4" /> 选择 .txt 一键导入
              </Button>
              <Button variant="outline" onPress={handleExportTXT}>
                <Download className="size-4" /> 导出当前词库 .txt
              </Button>
            </div>
            <Textarea
              rows={3}
              placeholder={"也可直接粘贴多行词库：\n加微信\n代开发票|5|contains|高危广告"}
              value={bulkText}
              onChange={(e) => setBulkText(e.target.value)}
            />
            <Button variant="secondary" size="sm" onPress={handleBulkImport} isDisabled={!bulkText.trim()}>
              导入上方粘贴内容
            </Button>
            {importRes && (
              <div className="text-xs rounded-lg bg-muted p-2.5 space-y-1">
                <div>
                  导入完成：共解析 <b>{importRes.total_lines}</b> 行，新增 <b>{importRes.imported}</b> 条，跳过重复/无效{" "}
                  <b>{importRes.skipped}</b> 条。
                </div>
                {importRes.errors && importRes.errors.length > 0 && (
                  <div className="text-destructive">{importRes.errors.join("；")}</div>
                )}
              </div>
            )}
          </CardContent>
        </Card>
      </div>

      {error && <div className="rounded-lg bg-destructive/10 text-destructive text-sm px-3 py-2">{error}</div>}

      <Card>
        <CardHeader className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
          <div>
            <CardTitle className="text-base">当前群屏蔽词列表（{words.length}）</CardTitle>
            <CardDescription>实时生效，触发后交由惩罚规则引擎计算禁言或踢出</CardDescription>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <div className="relative flex-1 sm:flex-initial">
              <Search className="size-4 absolute left-2.5 top-2.5 text-muted-foreground" />
              <Input
                className="pl-8 w-full sm:w-52 h-9"
                placeholder="搜索屏蔽词或分类..."
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value)
                  load(e.target.value)
                }}
              />
            </div>
            {words.length > 0 && (
              <Button
                variant="destructive"
                size="sm"
                onPress={async () => {
                  if (confirm("确认清空本群所有屏蔽词？")) {
                    await api.clearWords()
                    await load()
                  }
                }}
              >
                清空词库
              </Button>
            )}
          </div>
        </CardHeader>
        <CardContent>
          {words.length === 0 ? (
            <div className="text-center py-8 text-sm text-muted-foreground">暂无屏蔽词，可手动添加或一键导入 .txt 文件</div>
          ) : (
            <div className="divide-y rounded-lg border">
              {words.map((w) => (
                <div key={w.id} className="flex items-center justify-between gap-3 px-3 py-2.5 text-sm">
                  <div className="flex items-center gap-2.5 min-w-0">
                    <Switch isSelected={w.enabled} onChange={(val) => handleToggle(w, val)} />
                    <span className="font-medium truncate">{w.word}</span>
                    <Badge variant="outline">{w.match_type}</Badge>
                    <Badge variant="secondary">权重 +{w.weight}</Badge>
                    {w.category && <Badge variant="outline">{w.category}</Badge>}
                  </div>
                  <Button variant="ghost" size="icon-sm" onPress={() => handleDelete(w.id)}>
                    <Trash2 className="size-4 text-destructive" />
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
