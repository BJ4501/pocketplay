/** 从 catch 到的未知错误里取出可展示的中文消息，避免各处 `catch (err: any)` */
export function getErrorMessage(err: unknown, fallback = '操作失败'): string {
  if (err instanceof Error && err.message) return err.message
  if (typeof err === 'string' && err) return err
  return fallback
}