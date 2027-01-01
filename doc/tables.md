# 博客程序的表结构体

## 文章表
```sql
CREATE TABLE `article`
(
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `category_id` BIGINT          NOT NULL COMMENT '所属分类ID，关联 category.id',
    `user_id`    BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '作者用户ID，关联 user.id',
    `created_at` DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    `title`      VARCHAR(255) NOT NULL COMMENT '文章标题',
    `content`    LONGTEXT     NOT NULL COMMENT '文章正文（Markdown 或富文本 HTML）',
    `status`     TINYINT      NOT NULL DEFAULT 1 COMMENT '文章状态：0 草稿，1 已发布',
    `view_count` INT UNSIGNED    NOT NULL DEFAULT 0      COMMENT '累计浏览次数（同一访客窗口期内去重累加）',
    PRIMARY KEY (`id`),
    KEY `idx_category_id` (`category_id`),
    KEY `idx_status` (`status`),
    KEY `idx_user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='文章表（元数据与正文；作者展示名按 user_id 关联 user 表读取）';
```

## 分类表
```sql
CREATE TABLE `category`
(
    `id`        BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `name`      VARCHAR(64)     NOT NULL COMMENT '分类名字',
    `parent_id` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '父分类ID，0 表示顶级分类',
    PRIMARY KEY (`id`),
    KEY `idx_parent_id` (`parent_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='分类表';
```

## 标签表
```sql
CREATE TABLE `tag`
(
    `id`   BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `name` VARCHAR(64)     NOT NULL COMMENT '标签名字',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='标签表';
```

## 配置表
```sql
CREATE TABLE `config`
(
    `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `name`       VARCHAR(128)    NOT NULL COMMENT '配置名字',
    `value`      TEXT            NOT NULL COMMENT '配置值',
    `group_name` VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '所属分组',
    `remarks`    VARCHAR(500)    NOT NULL DEFAULT '' COMMENT '配置备注：含义、单位、使用位置',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_name` (`name`),
    KEY `idx_group_name` (`group_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='配置表';
```

## 文章标签关系表
```sql
CREATE TABLE `article_tag`
(
    `article_id` BIGINT UNSIGNED NOT NULL COMMENT '文章ID',
    `tag_id`     BIGINT UNSIGNED NOT NULL COMMENT '标签ID',
    PRIMARY KEY (`article_id`, `tag_id`),
    KEY `idx_tag_id` (`tag_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='文章标签关系表';
```

## 文章点赞表
```sql
CREATE TABLE `article_like`
(
    `article_id` BIGINT UNSIGNED NOT NULL COMMENT '文章ID',
    `user_id`    BIGINT UNSIGNED NOT NULL COMMENT '点赞用户ID',
    `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '点赞时间',
    PRIMARY KEY (`article_id`, `user_id`),
    KEY `idx_user_id` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='文章点赞表';
```

## 用户置顶文章表
```sql
CREATE TABLE `user_pinned_article`
(
    `user_id`    BIGINT          NOT NULL COMMENT '用户ID',
    `article_id` BIGINT UNSIGNED NOT NULL COMMENT '文章ID',
    `sort`       INT             NOT NULL DEFAULT 0 COMMENT '展示顺序，越小越靠前',
    PRIMARY KEY (`user_id`, `article_id`),
    KEY `idx_user_sort` (`user_id`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户置顶文章表';
```

## 邮箱验证码表
```sql
CREATE TABLE `email_code`
(
    `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `purpose`      VARCHAR(32)     NOT NULL COMMENT '验证码用途',
    `email_hash`   VARCHAR(64)     NOT NULL COMMENT '邮箱SHA-256哈希',
    `code`         VARCHAR(16)     NOT NULL COMMENT '验证码',
    `attempts`     INT             NOT NULL DEFAULT 0 COMMENT '错误尝试次数',
    `last_sent_at` DATETIME        NOT NULL COMMENT '上次发送时间',
    `expires_at`   DATETIME        NOT NULL COMMENT '过期时间',
    `created_at`   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_purpose_email_hash` (`purpose`, `email_hash`),
    KEY `idx_expires_at` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='邮箱验证码表';
```

> 服务启动时由 `AutoMigrate` 自动创建/补列的表：`comment`、`comment_review_log`、`chat_messages`、`chat_reports`、`cyber_debates`、`email_code`、`role`、`permission`、`audit_log`、`article_tag`、`article_like`、`user_role`、`user_pinned_article`、`user_identity`、`user_auth_state`；`user`、`article`、`category`、`tag`、`config` 为核心基础表，新环境需先按本文档建表。`audit_log` 统一承载后台审计（`module=admin`）、聊天室审计（`module=chat`）与内容审核记录（`module=chat_moderation`），聊天室全员禁言设置持久化在 `config` 表的 `chat.global_muted` 配置项中。

## 账号安全状态表 user_auth_state（与 user 一对一，全站鉴权使用）
```sql
CREATE TABLE `user_auth_state`
(
    `user_id`        BIGINT       NOT NULL COMMENT '用户ID，关联 user.id（一对一主键）',
    `token_version`  BIGINT       NOT NULL DEFAULT 0 COMMENT '令牌版本：改密/登出/封禁/角色变更时 +1，使旧 JWT 立即失效',
    `banned_forever` TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '是否永久封禁：1 是 0 否',
    `banned_until`   DATETIME     DEFAULT NULL COMMENT '限时封禁截止时间；未封禁或永久封禁为 NULL',
    `banned_at`      DATETIME     DEFAULT NULL COMMENT '封禁操作时间',
    `ban_reason`     VARCHAR(200) NOT NULL DEFAULT '' COMMENT '封禁原因（面向用户展示）',
    `updated_at`     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '最后更新时间',
    PRIMARY KEY (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户账号安全状态表（与 user 一对一，全站鉴权使用）';
```

# 用户数据表
```sql
CREATE TABLE `user`
(
    `id`              BIGINT          NOT NULL AUTO_INCREMENT COMMENT '主键ID，注册时生成的十位数字账号',
    `nickname`        VARCHAR(64)     NOT NULL COMMENT '用户昵称（展示昵称，允许重名）',
    `email`           VARCHAR(255)    NOT NULL COMMENT '绑定邮箱（AES-256-GCM 密文，登录账号）',
    `password_hash`   VARCHAR(255)    NOT NULL COMMENT '密码哈希（SHA-256 摘要经 bcrypt 处理，禁止存明文）',
    `created_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '注册时间',
    `email_hash`      VARCHAR(64)     NOT NULL COMMENT '邮箱查找哈希（SHA-256），登录查找与唯一性校验使用',
    `muted_until`     DATETIME        DEFAULT NULL COMMENT '禁言截止时间；NULL 或已过期表示未禁言',
    `avatar`          VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '头像图片访问地址',
    `signature`       VARCHAR(255)    NOT NULL DEFAULT '' COMMENT '个性签名',
    `address`         VARCHAR(128)    NOT NULL DEFAULT '' COMMENT '现居地址',
    `education`       TEXT COMMENT '毕业院校与求学经历（纯文本）',
    `work_experience` TEXT COMMENT '工作经历与就业情况（纯文本）',
    `social_accounts` TEXT COMMENT '社交账号列表（JSON 数组，元素为 name/url；GitHub 等统一在此维护）',
    `tech_fields`     TEXT COMMENT '技术领域标签列表（JSON 字符串数组）',
    `hobbies`         TEXT COMMENT '兴趣爱好标签列表（JSON 字符串数组）',
    `updated_at`      DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '最后更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_email_hash` (`email_hash`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COMMENT ='用户表（账号核心信息、个人资料与禁言状态；token版本与封禁见 user_auth_state）';
```

> 新用户注册时由后端随机生成 10 位数字 ID（1000000000~9999999999）作为主键，登录统一使用「邮箱 + 密码 + 邮箱验证码」；注册成功后在同一事务内初始化对应的 `user_auth_state` 记录。
> 昵称只作展示，允许重名，账号之间以 ID 区分；邮箱经 AES-256-GCM 加密存储，唯一性由 `email_hash`（SHA-256）保证，注册时需先发送邮箱验证码证明邮箱属于本人（2 分钟内有效）。
> 角色统一由 RBAC 表（`role` / `user_role`）维护，不再在 `user` 表保存角色字段；置顶文章见 `user_pinned_article`；对外展示身份见 `user_identity`；内置 `admin` 角色为超级管理员。
> 原 `user_profile` 一对一资料表已并入 `user`（头像、签名、地址、求学/工作经历、社交账号、技术领域、兴趣爱好），存量库迁移脚本见 `doc/migrations/20261230_merge_user_profile_into_user.sql`。

## 用户展示身份表 user_identity（与 user 一对多，最多 3 条）
```sql
CREATE TABLE `user_identity`
(
    `id`       BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `user_id`  BIGINT          NOT NULL COMMENT '用户ID，关联 user.id',
    `role_id`  BIGINT          DEFAULT NULL COMMENT '来源角色ID，关联 role.id；为 NULL 表示自定义头衔',
    `identity` VARCHAR(32)     DEFAULT NULL COMMENT '自定义头衔文本（最多 20 字）；来源于角色时为 NULL，展示时取 role.name',
    `sort`     INT             NOT NULL DEFAULT 0 COMMENT '展示顺序，1~3，越小越靠前',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_user_role` (`user_id`, `role_id`),
    UNIQUE KEY `uk_user_identity` (`user_id`, `identity`),
    KEY `idx_user_sort` (`user_id`, `sort`),
    CONSTRAINT `chk_user_identity_source` CHECK ((`role_id` IS NULL) <> (`identity` IS NULL))
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci COMMENT = '用户对外展示身份表（与 user 一对多，最多 3 条；仅展示不参与鉴权）';
```

> 每条身份二选一：`role_id` 非空表示来源于角色（展示时取 `role.name`，角色改名自动同步，角色停用或被收回后自动过滤），`identity` 非空表示自定义头衔。每用户最多 3 条（应用层校验），按 `sort` 升序展示；未配置任何记录时回退为"全部启用角色名按 `role.sort, role.id` 排序取前 3 个"。
> 管理员（`user:update-identity`）可通过 `PUT /admin/user/identity` 为目标用户设置角色身份与自定义头衔；本人可通过 `PUT /user/identities` 从自己拥有的启用角色中选择/移除并保序，自定义头衔只能由管理员新增。存量库迁移脚本见 `doc/migrations/20261230_add_user_identity_table.sql`。

# 文章评论表
```sql
CREATE TABLE `comment`
(
    `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键ID',
    `article_id`     BIGINT UNSIGNED NOT NULL COMMENT '文章ID',
    `user_id`        BIGINT UNSIGNED NOT NULL COMMENT '评论用户ID',
    `content`        VARCHAR(500)    NOT NULL COMMENT '评论内容',
    `status`         TINYINT         NOT NULL DEFAULT 0 COMMENT '评论状态：0待审 1已发布 2已驳回',
    `ai_status`      TINYINT         NOT NULL DEFAULT 0 COMMENT 'AI审阅状态：0待审阅 1已审阅 2审阅存疑 3审阅失败',
    `ai_reason`      VARCHAR(500)    NOT NULL DEFAULT '' COMMENT '最近一次审核理由（AI 或人工）',
    `ai_reviewed_at` DATETIME        DEFAULT NULL COMMENT '最近一次审核完成时间',
    `created_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '创建时间',
    PRIMARY KEY (`id`),
    KEY `idx_article_id` (`article_id`),
    KEY `idx_user_id` (`user_id`),
    KEY `idx_status` (`status`),
    KEY `idx_ai_status` (`ai_status`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci COMMENT ='文章评论表';
```

> AI 审核流程：查询 `status = 0 AND ai_status = 0` 的待审评论，审阅后更新 `ai_status`：
> 通过时 `ai_status = 1` 且 `status = 1`；驳回时 `ai_status = 1` 且 `status = 2` 并写入驳回理由；
> 存疑时 `ai_status = 2`、`status` 保持 0 并写入存疑理由；失败时 `ai_status = 3`、`status` 保持 0 并写入失败原因。

# 评论审核日志表
```sql
CREATE TABLE `comment_review_log`
(
    `id`                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '日志ID',
    `comment_id`        BIGINT UNSIGNED NOT NULL COMMENT '评论ID',
    `source`            VARCHAR(16)     NOT NULL COMMENT '来源：ai/rule/quota/manual/system',
    `reviewer_id`       BIGINT          DEFAULT NULL COMMENT '人工操作的管理员ID，非人工为 NULL',
    `model`             VARCHAR(64)     NOT NULL DEFAULT '' COMMENT 'AI 模型名',
    `decision`          VARCHAR(16)     NOT NULL DEFAULT '' COMMENT '结论：pass/reject/doubt/failed/published/rejected/re_review',
    `result_status`     TINYINT         NOT NULL DEFAULT 0 COMMENT '本次操作后的评论审核状态（ai_status）',
    `reason`            VARCHAR(500)    NOT NULL DEFAULT '' COMMENT 'AI 理由或人工审核理由',
    `success`           TINYINT(1)      NOT NULL DEFAULT 0 COMMENT 'AI 调用是否成功',
    `error`             VARCHAR(500)    NOT NULL DEFAULT '' COMMENT 'AI 调用失败原因',
    `latency_ms`        INT             NOT NULL DEFAULT 0 COMMENT 'AI 调用耗时(毫秒)',
    `prompt_tokens`     INT             NOT NULL DEFAULT 0 COMMENT '输入 token 数',
    `completion_tokens` INT             NOT NULL DEFAULT 0 COMMENT '输出 token 数',
    `created_at`        DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '审阅时间',
    PRIMARY KEY (`id`),
    KEY `idx_comment_created` (`comment_id`, `created_at`),
    KEY `idx_created_source` (`created_at`, `source`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_0900_ai_ci COMMENT ='评论审核日志表';
```

> 每次审核动作都会写入一条日志：AI 调用（`source=ai`，含模型、耗时、token 数与失败原因）、规则预检（`rule`）、额度拦截（`quota`）、人工通过/驳回/转入人工审阅（`manual`，带 `reviewer_id`）；`comment` 只保留当前状态与最近一次审核理由。

> AI 审阅的默认配置由服务启动时自动写入 `config` 表 `comment` 分组（含 `ai.review_prompt`）；`DEEPSEEK_API_KEY` 只放 `server/.env`。
> 站点基础配置由服务启动时自动写入 `config` 表 `site` 分组：`site.title`（站点标题）、`site.subtitle`（副标题）、`site.report_email`（前台举报邮箱）；`ai.`、`site.`、`legal.`、`chat.`、`comment.`、`cyber_debate.`、`upload.`、`rate_limit.`、`account.`、`article.`、`email.`、`auth.`、`security.` 前缀为内置配置，后台只允许修改值，不允许改名或删除。

## 测试数据
```sql
-- 分类：1-3 为顶级分类，4-10 为子分类
INSERT INTO `category` (`id`, `name`, `parent_id`) VALUES
(1, '技术', 0),
(2, '生活', 0),
(3, '学习', 0),
(4, '后端开发', 1),
(5, '前端开发', 1),
(6, '数据库', 1),
(7, '日常记录', 2),
(8, '随笔', 2),
(9, '学习笔记', 3),
(10, '求职面试', 3);

-- 标签
INSERT INTO `tag` (`id`, `name`) VALUES
(1, 'Go'),
(2, 'MySQL'),
(3, 'Gin'),
(4, 'Docker'),
(5, 'Redis'),
(6, '并发'),
(7, '面试'),
(8, '算法'),
(9, 'Linux'),
(10, 'Git'),
(11, '读书'),
(12, '生活');

-- 文章 20 篇（category_id：4 后端开发、6 数据库、9 学习笔记、10 求职面试）
INSERT INTO `article` (`id`, `category_id`, `title`, `content`, `view_count`) VALUES
(1, 4, 'Go 入门：环境搭建', '记录 Go 安装和第一个 Hello World。', 120),
(2, 4, 'Go 变量与基本类型', '整理 var、:= 和常用基本类型。', 98),
(3, 4, '数组与切片', '切片头和底层数组的关系。', 210),
(4, 4, 'map 的增删改查', 'map 的声明、遍历与删除。', 156),
(5, 4, '函数与多返回值', '函数定义、多返回值和错误处理。', 88),
(6, 4, '结构体与方法', '结构体定义、方法和接收者。', 134),
(7, 4, '接口与空接口', '接口定义和多态的基本用法。', 76),
(8, 4, 'goroutine 入门', 'go 关键字和 WaitGroup 的使用。', 245),
(9, 4, 'channel 通信', '无缓冲与有缓冲 channel 的区别。', 301),
(10, 6, 'MySQL 建表规范', '字符集、主键和索引的选择。', 180),
(11, 6, 'MySQL 索引原理', 'B+ 树索引和最左前缀原则。', 420),
(12, 4, 'Gin 路由入门', 'GET/POST 路由与参数绑定。', 356),
(13, 4, 'Gin 中间件', '中间件链和统一响应封装。', 267),
(14, 6, 'Redis 缓存实践', '缓存穿透、击穿和过期策略。', 198),
(15, 6, '用 Docker 跑 MySQL', '容器启动、端口映射和数据卷。', 233),
(16, 4, 'Linux 常用命令', '文件、进程和网络排查命令。', 145),
(17, 9, 'Git 分支管理', '分支、合并与冲突处理。', 112),
(18, 10, '算法：二分查找', '二分查找的边界处理。', 187),
(19, 10, 'Go 后端面试题整理', '整理常见 Go 后端面试题。', 512),
(20, 9, '读书笔记：Go 语言圣经', '记录前五章的阅读要点。', 93);

-- 文章与标签关联
INSERT INTO `article_tag` (`article_id`, `tag_id`) VALUES
(1, 1), (1, 9), (1, 10),
(2, 1), (3, 1), (4, 1), (5, 1), (6, 1), (7, 1),
(8, 1), (8, 6), (9, 1), (9, 6),
(10, 2), (11, 2), (11, 7),
(12, 3), (12, 1), (13, 3), (13, 1),
(14, 5), (14, 4), (15, 4), (15, 2),
(16, 9), (17, 10), (18, 8), (18, 7),
(19, 7), (19, 1), (19, 6),
(20, 11), (20, 1);
```