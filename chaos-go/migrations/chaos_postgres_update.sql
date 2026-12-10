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
