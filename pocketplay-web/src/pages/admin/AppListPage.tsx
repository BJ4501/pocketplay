import { useState, useEffect } from "react";
import { Link, useNavigate } from "react-router-dom";
import { AdminLayout } from "@/layouts/AdminLayout";
import { useResponsive } from "@/hooks/useResponsive";
import { Pagination } from "@/components/Pagination";
import { appsService } from "@/services/apps";
import type { AppInfo } from "@/types/app";
import { Plus, Pencil, Layers, Trash2 } from "lucide-react";

const PAGE_SIZE = 20;

export default function AppListPage() {
  const [apps, setApps] = useState<AppInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const { isMobile } = useResponsive();
  const navigate = useNavigate();

  useEffect(() => {
    loadApps();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [page]);

  const loadApps = async () => {
    setLoading(true);
    try {
      const res = await appsService.list({ page, page_size: PAGE_SIZE });
      setApps(res.data.data?.apps || []);
      setTotal(res.data.data?.total || 0);
    } catch (err) {
      console.error("Failed to load apps:", err);
    } finally {
      setLoading(false);
    }
  };

  const handleDelete = async (app: AppInfo) => {
    if (!confirm(`确定删除「${app.name}」及其所有版本？此操作不可撤销。`))
      return;
    try {
      await appsService.delete(app.id);
      setApps((prev) => prev.filter((a) => a.id !== app.id));
      setTotal((t) => Math.max(0, t - 1));
    } catch (err: any) {
      alert(err.message || "删除失败");
    }
  };

  if (isMobile) {
    return (
      <AdminLayout>
        <div className="space-y-3">
          <button
            onClick={() => navigate("/admin/upload")}
            className="w-full h-11 bg-primary text-white rounded-xl font-medium flex items-center justify-center gap-2"
          >
            <Plus size={18} />
            上传 APK
          </button>

          {loading ? (
            <div className="flex justify-center py-10">
              <div className="w-6 h-6 border-2 border-primary border-t-transparent rounded-full animate-spin" />
            </div>
          ) : (
            apps.map((app) => (
              <div
                key={app.id}
                className="bg-card border border-border rounded-xl p-3 space-y-2"
              >
                <div className="flex items-center gap-3">
                  <div className="w-10 h-10 rounded-lg bg-surface border border-border flex items-center justify-center shrink-0 p-1">
                    {app.icon_path ? (
                      <img
                        src={appsService.getIconUrl(app.id)}
                        alt={app.name}
                        className="w-full h-full object-contain"
                      />
                    ) : (
                      <span className="text-sm font-bold text-primary">
                        {app.name.charAt(0)}
                      </span>
                    )}
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="font-medium text-sm truncate">
                      {app.name}
                    </div>
                    <div className="text-xs text-text-secondary truncate">
                      {app.package_name}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-1.5 text-xs text-text-muted">
                  <span className="px-1.5 py-0.5 bg-surface rounded text-[11px]">
                    {app.category}
                  </span>
                  <span>{app.versions?.length || 0}个版本</span>
                </div>
                <div className="flex gap-2">
                  <button
                    onClick={() => navigate(`/admin/edit/${app.id}`)}
                    className="flex-1 flex items-center justify-center gap-1 px-3 py-1.5 text-xs border border-border rounded-lg hover:bg-surface"
                  >
                    <Pencil size={12} />
                    编辑
                  </button>
                  <button
                    onClick={() => navigate(`/admin/versions/${app.id}`)}
                    className="flex-1 flex items-center justify-center gap-1 px-3 py-1.5 text-xs border border-border rounded-lg hover:bg-surface"
                  >
                    <Layers size={12} />
                    版本
                  </button>
                  <button
                    onClick={() => handleDelete(app)}
                    className="flex items-center justify-center gap-1 px-3 py-1.5 text-xs border border-danger/30 text-danger rounded-lg hover:bg-danger/5"
                  >
                    <Trash2 size={12} />
                    删除
                  </button>
                </div>
              </div>
            ))
          )}

          <Pagination
            page={page}
            pageSize={PAGE_SIZE}
            total={total}
            onChange={setPage}
          />
        </div>
      </AdminLayout>
    );
  }

  return (
    <AdminLayout>
      <div className="flex items-center justify-between mb-6">
        <h2 className="text-xl font-bold">应用管理</h2>
        <Link
          to="/admin/upload"
          className="flex items-center gap-2 px-4 py-2 bg-primary text-white rounded-lg text-sm font-medium hover:bg-primary-dark transition-colors"
        >
          <Plus size={16} />
          上传 APK
        </Link>
      </div>

      {loading ? (
        <div className="flex justify-center py-10">
          <div className="w-6 h-6 border-2 border-primary border-t-transparent rounded-full animate-spin" />
        </div>
      ) : (
        <div className="bg-card border border-border rounded-xl overflow-hidden">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b border-border bg-surface">
                <th className="text-left px-4 py-3 font-medium text-text-secondary">
                  应用
                </th>
                <th className="text-left px-4 py-3 font-medium text-text-secondary">
                  包名
                </th>
                <th className="text-left px-4 py-3 font-medium text-text-secondary">
                  分类
                </th>
                <th className="text-center px-4 py-3 font-medium text-text-secondary whitespace-nowrap">
                  版本数量
                </th>
                <th className="text-right px-4 py-3 font-medium text-text-secondary">
                  操作
                </th>
              </tr>
            </thead>
            <tbody>
              {apps.map((app) => (
                <tr
                  key={app.id}
                  className="border-b border-border hover:bg-surface/50"
                >
                  <td className="px-4 py-3">
                    <div className="flex items-center gap-3">
                      <div className="w-8 h-8 rounded-lg bg-surface border border-border flex items-center justify-center shrink-0 p-1">
                        {app.icon_path ? (
                          <img
                            src={appsService.getIconUrl(app.id)}
                            alt={app.name}
                            className="w-full h-full object-contain"
                          />
                        ) : (
                          <span className="text-xs font-bold text-primary">
                            {app.name.charAt(0)}
                          </span>
                        )}
                      </div>
                      <span className="font-medium">{app.name}</span>
                    </div>
                  </td>
                  <td className="px-4 py-3 text-text-secondary font-mono text-xs">
                    {app.package_name}
                  </td>
                  <td className="px-4 py-3 whitespace-nowrap">
                    <span className="inline-block px-2 py-0.5 bg-surface border border-border rounded text-xs whitespace-nowrap">
                      {app.category}
                    </span>
                  </td>
                  <td className="px-4 py-3 text-center">
                    {app.versions?.length || 0}
                  </td>
                  <td className="px-4 py-3">
                    <div className="flex items-center justify-end gap-1">
                      <Link
                        to={`/admin/edit/${app.id}`}
                        className="p-2 text-text-secondary hover:text-primary hover:bg-surface rounded-lg transition-colors"
                        title="编辑"
                      >
                        <Pencil size={15} />
                      </Link>
                      <Link
                        to={`/admin/versions/${app.id}`}
                        className="p-2 text-text-secondary hover:text-primary hover:bg-surface rounded-lg transition-colors"
                        title="版本"
                      >
                        <Layers size={15} />
                      </Link>
                      <button
                        onClick={() => handleDelete(app)}
                        className="p-2 text-text-secondary hover:text-danger hover:bg-danger/5 rounded-lg transition-colors"
                        title="删除"
                      >
                        <Trash2 size={15} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {apps.length === 0 && (
                <tr>
                  <td
                    colSpan={5}
                    className="px-4 py-10 text-center text-text-secondary"
                  >
                    暂无应用，点击上方按钮上传 APK
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      <Pagination
        page={page}
        pageSize={PAGE_SIZE}
        total={total}
        onChange={setPage}
      />
    </AdminLayout>
  );
}
