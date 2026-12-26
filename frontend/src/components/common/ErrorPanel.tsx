import { AlertTriangle, RefreshCw } from 'lucide-react'

import { getErrorMessage } from '@/lib/errors'

/**
 * 列表查询错误横幅：列表页在表格上方统一渲染（§6.2「加载、错误、空三种状态每个列表都要显式处理」）。
 * 显示服务端错误信息 + 重试入口；空态与加载态由各页自己处理，这里只管「查询失败」。
 */
export default function ErrorPanel({
  error,
  onRetry,
  title = '列表加载失败',
}: {
  error: unknown
  onRetry?: () => void
  /** 横幅前缀文案，默认「列表加载失败」 */
  title?: string
}) {
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-3 rounded-card border border-poison-bg bg-poison-bg/40 px-4 py-2.5"
    >
      <span className="flex min-w-0 items-center gap-2 text-sm text-poison-text">
        <AlertTriangle className="h-4 w-4 shrink-0" aria-hidden />
        <span className="min-w-0 break-words">
          {title}：{getErrorMessage(error, '未知错误')}
        </span>
      </span>
      {onRetry && (
        <button
          type="button"
          onClick={onRetry}
          className="inline-flex h-7 shrink-0 items-center gap-1.5 rounded-ctl border border-line bg-s1 px-2.5 text-xs text-ink-3 hover:bg-s4"
        >
          <RefreshCw className="h-3.5 w-3.5" aria-hidden />
          重试
        </button>
      )}
    </div>
  )
}
