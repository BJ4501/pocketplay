import { useState } from "react";
import { Link } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AdminLayout } from "@/layouts/AdminLayout";
import { Pagination } from "@/components/Pagination";
import { Spinner } from "@/components/Spinner";
import { AppIcon } from "@/components/AppIcon";
import { appsService } from "@/services/apps";
import { queryKeys } from "@/services/queryKeys";
import { useToast } from "@/hooks/useToast";
import { useConfirm } from "@/hooks/useConfirm";
import { getErrorMessage } from "@/utils/helpers";
import type { AppSummary } from "@/types/app";
import { Plus, Pencil, Layers, Trash2 } from "lucide-react";

const PAGE_SIZE = 20;

export default function AppListPage() {
  const [page, setPage] = useState(1);
  const toast = useToast();
  const confirm = useConfirm();
  const queryClient = useQueryClient();

  const listParams = { page, page_size: PAGE_SIZE };
  const appsQuery = useQuery({
    queryKey: queryKeys.apps.list(listParams),
    queryFn: () => appsService.list(listParams),
  });
  const apps = appsQuery.data?.apps ?? [];
  const total = appsQuery.data?.total ?? 0;
  const loading = appsQuery.isPending;

  const deleteMutation = useMutation({
    mutationFn: (id: number) => appsService.delete(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: queryKeys.apps.all });
      toast("已删除应用", "success");
    },
    onError: (err) => toast(getErrorMessage(err, "删除失败"), "error"),
  });

  const handleDelete = async (app: AppSummary) => {
    const ok = await confirm({
      title: `删除「${app.name}」？`,
      description: "该应用的所有版本与文件都会被删除，此操作不可撤销。",
      confirmText: "删除",
      danger: true,
    });
    if (!ok) return;
    deleteMutation.mutate(app.id);
  };

  return (
    <AdminLayout>
      <div className="flex items-center justify-between mb-4 md:mb-6">
        <h2 className="text-lg md:text-xl font-bold">应用管理</h2>
        <Link
          to="/admin/upload"
          className="flex items-center gap-2 px-4 h-10 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary-dark transition-colors"
        >
          <Plus size={16} />
          上传 APK
        </Link>
      </div>

      {loading ? (
        <div className="flex justify-center py-10">
          <Spinner className="w-6 h-6" />
        </div>
      ) : (
        /* 一套 DOM：窄屏时元信息与操作按钮自动换行，宽屏排成一行 */
        <ul className="bg-card border border-border rounded-xl divide-y divide-border">
          {apps.map((app) => (
            <li key={app.id} className="flex flex-wrap items-center gap-x-3 gap-y-2 px-3 md:px-4 py-3">
              <div className="w-10 h-10 rounded-lg bg-surface border border-border flex items-center justify-center shrink-0 p-1">
                <AppIcon
                  src={app.icon_path ? appsService.getIconUrl(app.id) : undefined}
                  name={app.name}
                  letterClassName="text-sm font-bold text-primary"
                />
              </div>

              <div className="min-w-0 flex-1">
                <div className="font-medium text-sm truncate">{app.name}</div>
                <div className="text-xs text-text-secondary truncate">{app.package_name}</div>
                <div className="mt-0.5 flex items-center gap-1.5 text-[11px] text-text-muted">
                  <span className="px-1.5 py-0.5 bg-surface border border-border rounded">
                    {app.category}
                  </span>
                  <span>{app.version_count}个版本</span>
                </div>
              </div>

              <div className="flex items-center gap-1 shrink-0">
                <Link
                  to={`/admin/edit/${app.id}`}
                  className="w-11 h-11 md:w-9 md:h-9 flex items-center justify-center text-text-secondary hover:text-primary hover:bg-surface rounded-lg transition-colors"
                  title="编辑"
                  aria-label={`编辑 ${app.name}`}
                >
                  <Pencil size={15} />
                </Link>
                <Link
                  to={`/admin/versions/${app.id}`}
                  className="w-11 h-11 md:w-9 md:h-9 flex items-center justify-center text-text-secondary hover:text-primary hover:bg-surface rounded-lg transition-colors"
                  title="版本"
                  aria-label={`管理 ${app.name} 的版本`}
                >
                  <Layers size={15} />
                </Link>
                <button
                  onClick={() => handleDelete(app)}
                  className="w-11 h-11 md:w-9 md:h-9 flex items-center justify-center text-text-secondary hover:text-danger hover:bg-danger/5 rounded-lg transition-colors"
                  title="删除"
                  aria-label={`删除 ${app.name}`}
                >
                  <Trash2 size={15} />
                </button>
              </div>
            </li>
          ))}
          {apps.length === 0 && (
            <li className="px-4 py-10 text-center text-text-secondary">
              暂无应用，点击上方按钮上传 APK
            </li>
          )}
        </ul>
      )}

      <Pagination page={page} pageSize={PAGE_SIZE} total={total} onChange={setPage} />
    </AdminLayout>
  );
}
