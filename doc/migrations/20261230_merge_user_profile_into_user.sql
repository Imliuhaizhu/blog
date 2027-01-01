-- ============================================================
-- 合并 user_profile 到 user 表
-- 适用：MySQL 8.0（InnoDB / utf8mb4）
-- 说明：把 user_profile 的 1:1 资料字段并入 user，回填历史数据后删除 user_profile。
-- 注意：DDL 无法回滚，执行前请先备份数据库：
--   mysqldump -u root -p blog > backup_before_merge_user_profile.sql
-- 执行顺序：停服 -> 执行本脚本 -> 部署并启动新版后端。
-- 执行方式：
--   mysql -u root -p blog < doc/migrations/20261230_merge_user_profile_into_user.sql
-- ============================================================

-- 1. user 表新增个人资料字段（与 user_profile 列定义保持一致）
ALTER TABLE `user`
    ADD COLUMN `avatar`          VARCHAR(255) NOT NULL DEFAULT '' COMMENT '头像图片访问地址' AFTER `muted_until`,
    ADD COLUMN `signature`       VARCHAR(255) NOT NULL DEFAULT '' COMMENT '个性签名' AFTER `avatar`,
    ADD COLUMN `address`         VARCHAR(128) NOT NULL DEFAULT '' COMMENT '现居地址' AFTER `signature`,
    ADD COLUMN `education`       TEXT COMMENT '毕业院校与求学经历（纯文本）' AFTER `address`,
    ADD COLUMN `work_experience` TEXT COMMENT '工作经历与就业情况（纯文本）' AFTER `education`,
    ADD COLUMN `social_accounts` TEXT COMMENT '社交账号列表（JSON 数组，元素为 name/url；GitHub 等统一在此维护）' AFTER `work_experience`,
    ADD COLUMN `tech_fields`     TEXT COMMENT '技术领域标签列表（JSON 字符串数组）' AFTER `social_accounts`,
    ADD COLUMN `hobbies`         TEXT COMMENT '兴趣爱好标签列表（JSON 字符串数组）' AFTER `tech_fields`,
    ADD COLUMN `identity`        VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '自定义对外身份标识；为空时默认取最高启用的角色名称' AFTER `hobbies`,
    MODIFY COLUMN `updated_at`   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT '最后更新时间' AFTER `identity`;

-- 2. 回填历史数据：有 user_profile 的取其资料，没有的补空串，避免 TEXT 列留下 NULL
UPDATE `user` AS u
LEFT JOIN `user_profile` AS p ON p.user_id = u.id
SET u.avatar          = COALESCE(p.avatar, ''),
    u.signature       = COALESCE(p.signature, ''),
    u.address         = COALESCE(p.address, ''),
    u.education       = COALESCE(p.education, ''),
    u.work_experience = COALESCE(p.work_experience, ''),
    u.social_accounts = COALESCE(p.social_accounts, ''),
    u.tech_fields     = COALESCE(p.tech_fields, ''),
    u.hobbies         = COALESCE(p.hobbies, ''),
    u.identity        = COALESCE(p.identity, '');

-- 3. 校验：回填后 user 中的资料应与 user_profile 完全一致（mismatch 应为 0）
SELECT COUNT(*) AS mismatch
FROM `user_profile` AS p
LEFT JOIN `user` AS u ON u.id = p.user_id
WHERE u.id IS NULL
   OR NOT (u.avatar <=> COALESCE(p.avatar, ''))
   OR NOT (u.signature <=> COALESCE(p.signature, ''))
   OR NOT (u.address <=> COALESCE(p.address, ''))
   OR NOT (u.education <=> COALESCE(p.education, ''))
   OR NOT (u.work_experience <=> COALESCE(p.work_experience, ''))
   OR NOT (u.social_accounts <=> COALESCE(p.social_accounts, ''))
   OR NOT (u.tech_fields <=> COALESCE(p.tech_fields, ''))
   OR NOT (u.hobbies <=> COALESCE(p.hobbies, ''))
   OR NOT (u.identity <=> COALESCE(p.identity, ''));

-- 4. 删除已合并的 user_profile 表
DROP TABLE `user_profile`;
