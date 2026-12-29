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
-- 2026-12-25 改为 hash 索引：存量 url 存在超长值（单行 >2704 字节），btree 建索引报 SQLSTATE 54000；
-- hash 索引无行长限制，等值 JOIN 同样可命中。应用启动时也会在 AutoMigrate 后按方言自动补建此索引。
CREATE INDEX IF NOT EXISTS idx_browser_histories_url ON browser_histories USING hash (url);

-- 2026-12-25 家庭财务模块（internal/domain/finance）新增 8 张表，统一 finance_ 前缀
CREATE TABLE IF NOT EXISTS finance_accounts (
  id bigserial PRIMARY KEY,
  created_at timestamptz,
  updated_at timestamptz,
  is_deleted bigint DEFAULT 0,
  name varchar(100) NOT NULL,
  bank varchar(100) DEFAULT '',
  type varchar(20) NOT NULL,
  last4 varchar(4) DEFAULT '',
  balance double precision DEFAULT 0,
  lqt_yield double precision DEFAULT 0,
  credit_limit double precision DEFAULT 0,
  billing_day bigint DEFAULT 1,
  due_day bigint DEFAULT 10,
  note text DEFAULT '',
  archived boolean DEFAULT false
);
CREATE INDEX IF NOT EXISTS idx_finance_accounts_type ON finance_accounts(type);

CREATE TABLE IF NOT EXISTS finance_installments (
  id bigserial PRIMARY KEY,
  created_at timestamptz,
  updated_at timestamptz,
  is_deleted bigint DEFAULT 0,
  account_id bigint NOT NULL,
  title varchar(200) NOT NULL,
  total_amount double precision DEFAULT 0,
  total_periods bigint NOT NULL,
  paid_periods bigint DEFAULT 0,
  fee_rate double precision DEFAULT 0,
  period_amount double precision DEFAULT 0,
  start_date timestamptz,
  status varchar(20) DEFAULT 'active',
  note text DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_finance_installments_account_id ON finance_installments(account_id);
CREATE INDEX IF NOT EXISTS idx_finance_installments_status ON finance_installments(status);

CREATE TABLE IF NOT EXISTS finance_categories (
  id bigserial PRIMARY KEY,
  created_at timestamptz,
  updated_at timestamptz,
  is_deleted bigint DEFAULT 0,
  name varchar(50) NOT NULL,
  kind varchar(20) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_finance_categories_kind ON finance_categories(kind);

CREATE TABLE IF NOT EXISTS finance_transactions (
  id bigserial PRIMARY KEY,
  created_at timestamptz,
  updated_at timestamptz,
  is_deleted bigint DEFAULT 0,
  tx_date timestamptz NOT NULL,
  tx_datetime timestamptz,
  source varchar(20) DEFAULT '',
  raw_category varchar(100) DEFAULT '',
  category_id bigint,
  counterpart varchar(200) DEFAULT '',
  description varchar(300) DEFAULT '',
  amount double precision DEFAULT 0,
  direction varchar(20) DEFAULT '',
  transfer_to_account_id bigint,
  note text DEFAULT '',
  account_id bigint,
  trade_no varchar(100) DEFAULT '',
  merchant_no varchar(100) DEFAULT '',
  status varchar(50) DEFAULT '',
  is_effective boolean DEFAULT false,
  payment_method varchar(100) DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_finance_transactions_tx_date ON finance_transactions(tx_date);
CREATE INDEX IF NOT EXISTS idx_finance_transactions_source ON finance_transactions(source);
CREATE INDEX IF NOT EXISTS idx_finance_transactions_category_id ON finance_transactions(category_id);
CREATE INDEX IF NOT EXISTS idx_finance_transactions_direction ON finance_transactions(direction);
CREATE INDEX IF NOT EXISTS idx_finance_transactions_account_id ON finance_transactions(account_id);
CREATE INDEX IF NOT EXISTS idx_finance_transactions_trade_no ON finance_transactions(trade_no);
CREATE INDEX IF NOT EXISTS idx_finance_transactions_merchant_no ON finance_transactions(merchant_no);
CREATE INDEX IF NOT EXISTS idx_finance_transactions_is_effective ON finance_transactions(is_effective);
CREATE INDEX IF NOT EXISTS idx_finance_transactions_payment_method ON finance_transactions(payment_method);

CREATE TABLE IF NOT EXISTS finance_debts (
  id bigserial PRIMARY KEY,
  created_at timestamptz,
  updated_at timestamptz,
  is_deleted bigint DEFAULT 0,
  creditor varchar(100) NOT NULL,
  description varchar(300) DEFAULT '',
  total_amount double precision DEFAULT 0,
  paid_amount double precision DEFAULT 0,
  due_date timestamptz,
  note text DEFAULT '',
  settled boolean DEFAULT false
);

CREATE TABLE IF NOT EXISTS finance_incomes (
  id bigserial PRIMARY KEY,
  created_at timestamptz,
  updated_at timestamptz,
  is_deleted bigint DEFAULT 0,
  income_date timestamptz NOT NULL,
  source varchar(100) NOT NULL,
  amount double precision DEFAULT 0,
  note text DEFAULT '',
  account_id bigint
);
CREATE INDEX IF NOT EXISTS idx_finance_incomes_income_date ON finance_incomes(income_date);
CREATE INDEX IF NOT EXISTS idx_finance_incomes_account_id ON finance_incomes(account_id);

CREATE TABLE IF NOT EXISTS finance_deposits (
  id bigserial PRIMARY KEY,
  created_at timestamptz,
  updated_at timestamptz,
  is_deleted bigint DEFAULT 0,
  name varchar(200) NOT NULL,
  type varchar(20) NOT NULL,
  principal double precision DEFAULT 0,
  annual_rate double precision DEFAULT 0,
  start_date timestamptz,
  end_date timestamptz,
  is_floating boolean DEFAULT false,
  current_value double precision DEFAULT 0,
  note text DEFAULT '',
  account_id bigint
);
CREATE INDEX IF NOT EXISTS idx_finance_deposits_type ON finance_deposits(type);
CREATE INDEX IF NOT EXISTS idx_finance_deposits_account_id ON finance_deposits(account_id);

CREATE TABLE IF NOT EXISTS finance_assets (
  id bigserial PRIMARY KEY,
  created_at timestamptz,
  updated_at timestamptz,
  is_deleted bigint DEFAULT 0,
  name varchar(200) NOT NULL,
  category varchar(50) DEFAULT '',
  purchase_date timestamptz,
  purchase_price double precision DEFAULT 0,
  used_since timestamptz,
  current_value double precision DEFAULT 0,
  condition varchar(20) DEFAULT 'in_use',
  location varchar(100) DEFAULT '',
  account_id bigint,
  serial_no varchar(100) DEFAULT '',
  note text DEFAULT '',
  archived boolean DEFAULT false
);
CREATE INDEX IF NOT EXISTS idx_finance_assets_account_id ON finance_assets(account_id);

-- 2026-12-25 余额观察点：某日日末的账户真实余额快照，替代单值「当前余额」；
-- 推算余额 = 最新观察点 + 该点之后的净流，相邻观察点区间差即对账差异。
CREATE TABLE IF NOT EXISTS finance_balance_observes (
  id bigserial PRIMARY KEY,
  created_at timestamptz,
  updated_at timestamptz,
  is_deleted bigint DEFAULT 0,
  account_id bigint NOT NULL,
  observed_at timestamptz NOT NULL,
  balance double precision DEFAULT 0,
  lqt_yield double precision,
  source varchar(20) DEFAULT 'manual',
  note varchar(200) DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_finance_balance_observes_account_id ON finance_balance_observes(account_id);
CREATE INDEX IF NOT EXISTS idx_finance_balance_observes_observed_at ON finance_balance_observes(observed_at);

-- 2026-12-25 银行流水导入：交易明细新增 dedup_key 列（无交易单号的流水按 日期|金额|对方|摘要 哈希）。
-- trade_no 仍保留给钱包类真实单号；dedup_key 仅用于银行流水去重，索引与 trade_no 解耦避免冲突。
ALTER TABLE finance_transactions ADD COLUMN IF NOT EXISTS dedup_key varchar(100) DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_finance_transactions_dedup_key ON finance_transactions(dedup_key);

-- 2026-12-25 账户体系重构：真实账户（手动管理）与导入自动识别的原账号解耦。
-- finance_accounts 加 kind：real=真实账户（手动建，余额观察点挂这里），imported=导入自动识别（挂载到 real）。
ALTER TABLE finance_accounts ADD COLUMN IF NOT EXISTS kind varchar(20) NOT NULL DEFAULT 'real';
CREATE INDEX IF NOT EXISTS idx_finance_accounts_kind ON finance_accounts(kind);
-- source：仅 imported 有值，标明识别来源平台（微信/支付宝/...）
ALTER TABLE finance_accounts ADD COLUMN IF NOT EXISTS source varchar(20) DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_finance_accounts_source ON finance_accounts(source);
-- parent_id：imported 挂载到的 real 账户 ID；空=待整理，等待用户手动挂载
ALTER TABLE finance_accounts ADD COLUMN IF NOT EXISTS parent_id bigint;
CREATE INDEX IF NOT EXISTS idx_finance_accounts_parent_id ON finance_accounts(parent_id);

-- 2026-12-29 跨账单源内部划转配对：finance_transactions 自关联。
-- 同一笔「自己名下账户间的转账」在银行流水（expense/income 腿）与钱包账单（neutral 腿）
-- 各出现一行，此表把两行一一关联；看板毛支出聚合两侧同时排除，对账 / 明细语义不变。
-- tx_id_low < tx_id_high；一笔交易最多参与一条关联；解除关联为物理删除（软删行会占用唯一索引）。
CREATE TABLE IF NOT EXISTS finance_transaction_links (
  id bigserial PRIMARY KEY,
  created_at timestamptz,
  updated_at timestamptz,
  is_deleted bigint DEFAULT 0,
  tx_id_low bigint NOT NULL,
  tx_id_high bigint NOT NULL,
  kind varchar(30) NOT NULL DEFAULT 'internal_transfer',
  status varchar(10) NOT NULL DEFAULT 'auto',
  matched_by varchar(100) DEFAULT '',
  note varchar(200) DEFAULT ''
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_finance_tx_links_pair ON finance_transaction_links(tx_id_low, tx_id_high) WHERE is_deleted = 0;
CREATE INDEX IF NOT EXISTS idx_finance_tx_links_low ON finance_transaction_links(tx_id_low);
CREATE INDEX IF NOT EXISTS idx_finance_tx_links_high ON finance_transaction_links(tx_id_high);

-- 2026-12-29 taskplan 分域适配：
-- domain: general(通用) / work(工作) / learning(学习)；
-- workflow_state: work 八态（inbox/this_week/developing/pending_deploy/waiting_frontend/waiting_test/waiting_other/done）
--                 或 learning 四态（queued/practicing/reviewing/mastered）；
-- priority_level: 工作 P0–P3，与数值 priority 同步；mastery: 学习掌握度 0–5（人工确认后写入）；
-- due_at: 期望完成时间；meta: 域特有 JSON 属性（公开库只放脱敏摘要与相对引用）。
ALTER TABLE task_plans ADD COLUMN IF NOT EXISTS domain text NOT NULL DEFAULT 'general';
ALTER TABLE task_plans ADD COLUMN IF NOT EXISTS workflow_state text;
ALTER TABLE task_plans ADD COLUMN IF NOT EXISTS priority_level text;
ALTER TABLE task_plans ADD COLUMN IF NOT EXISTS due_at timestamptz;
ALTER TABLE task_plans ADD COLUMN IF NOT EXISTS mastery bigint;
ALTER TABLE task_plans ADD COLUMN IF NOT EXISTS meta text;
CREATE INDEX IF NOT EXISTS idx_task_plans_domain ON task_plans(domain);
CREATE INDEX IF NOT EXISTS idx_task_plans_domain_workflow_state ON task_plans(domain, workflow_state);

-- 2026-12-29 taskflow 新任务管理模块（与 taskplan 平行，迁移验证后旧模块下线）：
-- 概念分层：tf_projects 容器树 / tf_tasks 工作项 / tf_schedules 排期策略 /
-- tf_occurrences 执行实例 / tf_cards FSRS 记忆卡 / tf_events 活动日志。
CREATE TABLE IF NOT EXISTS tf_projects (
  id bigserial PRIMARY KEY,
  created_at timestamptz, updated_at timestamptz, is_deleted bigint DEFAULT 0,
  parent_id bigint, name varchar(200) NOT NULL, order_num bigint DEFAULT 0,
  remark text, archived boolean DEFAULT false, legacy_ref varchar(64)
);
CREATE INDEX IF NOT EXISTS idx_tf_projects_parent ON tf_projects(parent_id);
CREATE INDEX IF NOT EXISTS idx_tf_projects_legacy ON tf_projects(legacy_ref);

CREATE TABLE IF NOT EXISTS tf_tasks (
  id bigserial PRIMARY KEY,
  created_at timestamptz, updated_at timestamptz, is_deleted bigint DEFAULT 0,
  project_id bigint, parent_id bigint,
  kind varchar(32) NOT NULL DEFAULT 'todo', title varchar(300) NOT NULL, notes text,
  status varchar(16) DEFAULT 'active', workflow_state varchar(32), priority varchar(8) DEFAULT 'P2',
  due_at timestamptz, link varchar(500), raw_link varchar(500), content_size bigint DEFAULT 0,
  mastery bigint, meta text, order_num bigint DEFAULT 0, archived boolean DEFAULT false, legacy_ref varchar(64)
);
CREATE INDEX IF NOT EXISTS idx_tf_tasks_project ON tf_tasks(project_id);
CREATE INDEX IF NOT EXISTS idx_tf_tasks_parent ON tf_tasks(parent_id);
CREATE INDEX IF NOT EXISTS idx_tf_tasks_kind ON tf_tasks(kind);
CREATE INDEX IF NOT EXISTS idx_tf_tasks_status ON tf_tasks(status);
CREATE INDEX IF NOT EXISTS idx_tf_tasks_legacy ON tf_tasks(legacy_ref);

CREATE TABLE IF NOT EXISTS tf_schedules (
  id bigserial PRIMARY KEY,
  created_at timestamptz, updated_at timestamptz, is_deleted bigint DEFAULT 0,
  task_id bigint NOT NULL, strategy varchar(16) NOT NULL, params text,
  lookahead bigint DEFAULT 1, miss_policy varchar(16) DEFAULT 'catch_up'
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_tf_schedules_task ON tf_schedules(task_id) WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS tf_occurrences (
  id bigserial PRIMARY KEY,
  created_at timestamptz, updated_at timestamptz, is_deleted bigint DEFAULT 0,
  task_id bigint NOT NULL, scheduled_at timestamptz NOT NULL,
  started_at timestamptz, completed_at timestamptz, deadline timestamptz,
  status varchar(16) DEFAULT 'scheduled', outcome text, rating bigint
);
CREATE INDEX IF NOT EXISTS idx_tf_occ_task_sched ON tf_occurrences(task_id, scheduled_at);
CREATE INDEX IF NOT EXISTS idx_tf_occ_status ON tf_occurrences(status);
CREATE INDEX IF NOT EXISTS idx_tf_occ_scheduled ON tf_occurrences(scheduled_at);

CREATE TABLE IF NOT EXISTS tf_cards (
  id bigserial PRIMARY KEY,
  created_at timestamptz, updated_at timestamptz, is_deleted bigint DEFAULT 0,
  task_id bigint NOT NULL, due timestamptz,
  stability double precision DEFAULT 0, difficulty double precision DEFAULT 0,
  elapsed_days bigint DEFAULT 0, scheduled_days bigint DEFAULT 0,
  reps bigint DEFAULT 0, lapses bigint DEFAULT 0, state bigint DEFAULT 0, last_review_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_tf_cards_task ON tf_cards(task_id) WHERE is_deleted = 0;

CREATE TABLE IF NOT EXISTS tf_events (
  id bigserial PRIMARY KEY,
  task_id bigint NOT NULL, occurrence_id bigint,
  type varchar(32) NOT NULL, payload text, actor varchar(64),
  created_at timestamptz DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_tf_events_task ON tf_events(task_id);
CREATE INDEX IF NOT EXISTS idx_tf_events_type ON tf_events(type);
CREATE INDEX IF NOT EXISTS idx_tf_events_created ON tf_events(created_at);
