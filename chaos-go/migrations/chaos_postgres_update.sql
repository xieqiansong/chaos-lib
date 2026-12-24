-- chaos_postgres_update.sql
-- 变动日志（增量 DDL）。先应用 chaos_postgres_schema.sql 快照，再按时间顺序应用本文件。
-- chaos_postgres_schema.sql 为手动导出的基准快照，请勿修改；所有结构变动追加到本文件末尾并注明日期与用途。

-- 2026-12-10 端口转发新增来源标识：manual=手动创建，svcreg:<节点>=服务注册自动创建，stun=STUN 自动创建
ALTER TABLE port_forwarding ADD COLUMN IF NOT EXISTS source varchar(64) NOT NULL DEFAULT 'manual';


-- 2026-12-10 服务注册新增暴露方式：local=客户端本机 ssh -L，remote=SSH 服务器侧 ssh -R
ALTER TABLE service_registry ADD COLUMN IF NOT EXISTS expose_mode varchar(16) NOT NULL DEFAULT 'local';

-- 2026-12-10 服务注册拆分「服务节点（地址）」与「暴露节点（node_id）」
ALTER TABLE service_registry ADD COLUMN IF NOT EXISTS exposure_node varchar(64) NOT NULL DEFAULT '';
UPDATE service_registry SET exposure_node = provider_node WHERE expose_mode = 'remote' AND exposure_node = '';

-- 2026-12-21 书签同步改为按设备全量替换：主键语义变为 "<device>:<节点id>"，新增 device 与 node_id 列；
-- 存量数据（device=''）会在扩展新版本首次同步时整体清理重建，无需手动迁移数据。
ALTER TABLE bookmarks ADD COLUMN IF NOT EXISTS device varchar(64) NOT NULL DEFAULT '';
ALTER TABLE bookmarks ADD COLUMN IF NOT EXISTS node_id varchar(64) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_bookmarks_device ON bookmarks(device);

-- 2026-12-22 接口访问日志新增 request_id（贯穿响应/日志/apilog）并支持按 requestId 查询
ALTER TABLE api_logs ADD COLUMN IF NOT EXISTS request_id varchar(64) NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_api_logs_request_id ON api_logs(request_id);

-- 2026-12-24 browser_histories.url 加索引：frequent/bookmarks 接口按 url JOIN 两表，
-- 无索引时 SQLite 全表扫描叠加 WAL 写竞争导致接口 26s+ 超时
CREATE INDEX IF NOT EXISTS idx_browser_histories_url ON browser_histories(url);
