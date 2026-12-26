-- DESTRUCTIVE. Use only on a disposable MySQL 8 database.
-- ============================================================
-- be261028 group-buy marketing system - database initialization script
-- ============================================================

CREATE DATABASE IF NOT EXISTS `be261028` DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin;
USE `be261028`;

SET NAMES utf8mb4;


-- ------------------------------------------------------------
-- Group-buy activities
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `group_buy_activity`;
CREATE TABLE `group_buy_activity` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT 'Auto-increment',
  `activity_id` bigint NOT NULL COMMENT 'Activity id',
  `revision` bigint NOT NULL DEFAULT 1 COMMENT 'Pricing configuration revision',
  `activity_name` varchar(128) NOT NULL COMMENT 'Activity name',
  `discount_id` varchar(8) NOT NULL COMMENT 'Discount id',
  `group_type` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Group type (0 auto-complete, 1 target-based)',
  `take_limit_count` int NOT NULL DEFAULT '1' COMMENT 'Max participations per user',
  `target` int NOT NULL DEFAULT '1' COMMENT 'Team target size',
  `valid_time` int NOT NULL DEFAULT '15' COMMENT 'Team validity duration (minutes)',
  `status` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Activity status (0 created, 1 effective, 2 overdue, 3 abandoned)',
  `start_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Activity start time',
  `end_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Activity end time',
  `tag_id` varchar(8) DEFAULT NULL COMMENT 'Crowd tag rule identifier',
  `tag_scope` varchar(4) DEFAULT NULL COMMENT 'Crowd tag rule scope (multi-select; 1 visibility restriction, 2 participation restriction)',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Create time',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT 'Update time',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_activity_id` (`activity_id`),
  UNIQUE KEY `uq_activity_discount` (`discount_id`),
  CHECK (status BETWEEN 0 AND 3 AND group_type IN (0,1) AND revision > 0),
  CHECK (target BETWEEN 1 AND 1000 AND valid_time BETWEEN 1 AND 153722867 AND take_limit_count > 0 AND start_time < end_time)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='Group-buy activities';

INSERT INTO `group_buy_activity` (`id`, `activity_id`, `activity_name`, `discount_id`, `group_type`, `take_limit_count`, `target`, `valid_time`, `status`, `start_time`, `end_time`, `tag_id`, `tag_scope`, `create_time`, `update_time`)
VALUES (1,100123,'Demo activity','25120207',0,1,1,15,1,'2024-12-07 10:19:40','2029-12-07 10:19:40',NULL,NULL,'2024-12-07 10:19:40','2025-03-16 17:43:11');

-- ------------------------------------------------------------
-- Group-buy discounts
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `group_buy_discount`;
CREATE TABLE `group_buy_discount` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT COMMENT 'Auto-increment id',
  `discount_id` varchar(8) NOT NULL COMMENT 'Discount id',
  `discount_name` varchar(64) NOT NULL COMMENT 'Discount title',
  `discount_desc` varchar(256) NOT NULL COMMENT 'Discount description',
  `discount_type` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Discount type (0: base, 1: crowd tag)',
  `discount_method` ENUM('FIXED_AMOUNT_OFF', 'THRESHOLD_AMOUNT_OFF', 'FIXED_PRICE', 'PERCENTAGE_DISCOUNT') NOT NULL COMMENT 'Discount calculation method',
  `discount_expression` varchar(32) NOT NULL COMMENT 'Parameters for the discount method',
  `tag_id` varchar(8) DEFAULT NULL COMMENT 'Crowd tag restricting this discount',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Create time',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT 'Update time',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_discount_id` (`discount_id`),
  CHECK (discount_type = 0 OR (discount_type = 1 AND tag_id IS NOT NULL AND tag_id <> ''))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

INSERT INTO `group_buy_discount` (`id`, `discount_id`, `discount_name`, `discount_desc`, `discount_type`, `discount_method`, `discount_expression`, `tag_id`, `create_time`, `update_time`)
VALUES (1,'25120207','Demo discount','Demo discount',0,'FIXED_AMOUNT_OFF','20',NULL,'2024-12-07 10:20:15','2024-12-21 11:13:32');

-- ------------------------------------------------------------
-- Group-buy teams (user group orders)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `group_buy_order`;
CREATE TABLE `group_buy_order` (
  `id` int unsigned NOT NULL AUTO_INCREMENT COMMENT 'Auto-increment id',
  `team_id` varchar(8) NOT NULL COMMENT 'Team id',
  `activity_id` bigint NOT NULL COMMENT 'Activity id',
  `source` varchar(8) NOT NULL COMMENT 'Source',
  `channel` varchar(8) NOT NULL COMMENT 'Channel',
  `original_price` decimal(10,2) NOT NULL COMMENT 'Original price',
  `deduction_price` decimal(10,2) NOT NULL COMMENT 'Discount amount',
  `pay_price` decimal(10,2) NOT NULL COMMENT 'Payable price',
  `target_count` int NOT NULL COMMENT 'Target member count',
  `complete_count` int NOT NULL COMMENT 'Completed (paid) member count',
  `lock_count` int NOT NULL COMMENT 'Locked (in-progress) member count',
  `status` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Status (0 in progress, 1 completed, 2 failed, 3 completed with refunds)',
  `valid_start_time` datetime NOT NULL COMMENT 'Team validity start',
  `valid_end_time` datetime NOT NULL COMMENT 'Team validity end',
  `notify_type` ENUM('HTTP', 'KAFKA') NOT NULL COMMENT 'Notification transport',
  `notify_url` varchar(512) DEFAULT NULL COMMENT 'Callback URL (required for HTTP callbacks)',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Create time',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT 'Update time',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_team_id` (`team_id`),
  KEY `idx_team_activity` (`activity_id`,`status`,`valid_end_time`),
  CHECK (status BETWEEN 0 AND 3 AND target_count BETWEEN 1 AND 1000 AND valid_start_time < valid_end_time),
  CHECK (complete_count >= 0 AND complete_count <= lock_count AND lock_count <= target_count),
  CHECK (pay_price >= 0.01 AND deduction_price >= 0 AND pay_price + deduction_price = original_price)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- ------------------------------------------------------------
-- Group-buy order details
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `group_buy_order_list`;
CREATE TABLE `group_buy_order_list` (
  `id` int unsigned NOT NULL AUTO_INCREMENT COMMENT 'Auto-increment id',
  `user_id` varchar(64) NOT NULL COMMENT 'User id',
  `team_id` varchar(8) NOT NULL COMMENT 'Team id',
  `order_id` varchar(12) NOT NULL COMMENT 'Order id',
  `activity_id` bigint NOT NULL COMMENT 'Activity id',
  `start_time` datetime NOT NULL COMMENT 'Activity start time',
  `end_time` datetime NOT NULL COMMENT 'Activity end time',
  `goods_id` varchar(16) NOT NULL COMMENT 'Goods id',
  `source` varchar(8) NOT NULL COMMENT 'Source',
  `channel` varchar(8) NOT NULL COMMENT 'Channel',
  `original_price` decimal(10,2) NOT NULL COMMENT 'Original price',
  `deduction_price` decimal(10,2) NOT NULL COMMENT 'Discount amount',
  `pay_price` decimal(10,2) NOT NULL COMMENT 'Paid amount',
  `status` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Status; 0 initially locked, 1 paid, 2 refunded by user',
  `out_trade_no` varchar(32) NOT NULL COMMENT 'External trade number - guarantees caller idempotency',
  `out_trade_time` datetime DEFAULT NULL COMMENT 'External trade time',
  `biz_id` varchar(96) NOT NULL COMMENT 'Business unique id',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Create time',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT 'Update time',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_order_id` (`order_id`),
  UNIQUE KEY `uq_biz_id` (`biz_id`),
  UNIQUE KEY `uq_trade` (`user_id`,`out_trade_no`),
  KEY `idx_team_member` (`team_id`,`user_id`,`status`),
  KEY `idx_user_id_activity_id` (`user_id`,`activity_id`),
  CHECK (status IN (0,1,2)),
  CHECK (pay_price >= 0.01 AND deduction_price >= 0 AND pay_price + deduction_price = original_price)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- ------------------------------------------------------------
-- Notification tasks for settlements and refunds
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `notify_task`;
CREATE TABLE `notify_task` (
  `id` int unsigned NOT NULL AUTO_INCREMENT COMMENT 'Auto-increment id',
  `activity_id` bigint NOT NULL COMMENT 'Activity id',
  `team_id` varchar(8) NOT NULL COMMENT 'Team id',
  `notify_category` varchar(64) DEFAULT NULL COMMENT 'Callback category',
  `notify_type` ENUM('HTTP', 'KAFKA') NOT NULL COMMENT 'Notification transport',
  `kafka_topic` varchar(64) DEFAULT NULL COMMENT 'Kafka topic for the notification',
  `notify_url` varchar(512) DEFAULT NULL COMMENT 'Callback endpoint',
  `notify_count` int NOT NULL DEFAULT '0' COMMENT 'Callback attempt count',
  `notify_status` tinyint(1) NOT NULL DEFAULT '0' COMMENT 'Callback status [0 pending, 1 success, 2 retry, 3 error]',
  `parameter_json` mediumtext NOT NULL COMMENT 'Parameter payload',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Create time',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT 'Update time',
  PRIMARY KEY (`id`),
  KEY `idx_notify_status` (`notify_status`,`update_time`,`id`),
  CHECK (notify_status BETWEEN 0 AND 3 AND notify_count >= 0),
  KEY `idx_team_id` (`team_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin;

-- ------------------------------------------------------------
-- Source/channel goods-to-activity mapping
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sc_sku_activity`;
CREATE TABLE `sc_sku_activity` (
  `id` int unsigned NOT NULL AUTO_INCREMENT COMMENT 'Auto-increment id',
  `source` varchar(8) NOT NULL COMMENT 'Source',
  `channel` varchar(8) NOT NULL COMMENT 'Channel',
  `activity_id` bigint NOT NULL COMMENT 'Activity id',
  `goods_id` varchar(16) NOT NULL COMMENT 'Goods id',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Create time',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT 'Update time',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_sc_activity` (`activity_id`),
  UNIQUE KEY `uq_sc_goods` (`goods_id`),
  UNIQUE KEY `uq_sc_goodsid` (`source`,`channel`,`goods_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='Source/channel goods-to-activity mapping';

INSERT INTO `sc_sku_activity` (`id`, `source`, `channel`, `activity_id`, `goods_id`, `create_time`, `update_time`)
VALUES (1,'s01','c01',100123,'9890001','2025-01-01 13:15:54','2025-01-01 13:15:54');

-- ------------------------------------------------------------
-- Goods (SKU) catalog
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sku`;
CREATE TABLE `sku` (
  `id` int unsigned NOT NULL AUTO_INCREMENT COMMENT 'Auto-increment id',
  `source` varchar(8) NOT NULL COMMENT 'Source',
  `channel` varchar(8) NOT NULL COMMENT 'Channel',
  `goods_id` varchar(16) NOT NULL COMMENT 'Goods id',
  `goods_name` varchar(128) NOT NULL COMMENT 'Goods name',
  `original_price` decimal(10,2) NOT NULL COMMENT 'Goods price',
  `create_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP COMMENT 'Create time',
  `update_time` datetime NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT 'Update time',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uq_goods_id` (`goods_id`),
  CHECK (original_price >= 0.01)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin COMMENT='Goods (SKU) catalog';

INSERT INTO `sku` (`id`, `source`, `channel`, `goods_id`, `goods_name`, `original_price`, `create_time`, `update_time`)
VALUES (1,'s01','c01','9890001','Group-buy starter kit',100.00,'2024-12-21 11:10:06','2024-12-21 11:10:06');

-- ------------------------------------------------------------
-- Demo data: two-person team activity (goodsId=9890002, used to showcase the
-- team list). The home page can load it via /#/?goodsId=9890002; the
-- default goods remains 9890001.
-- ------------------------------------------------------------
INSERT INTO `group_buy_discount` (`id`, `discount_id`, `discount_name`, `discount_desc`, `discount_type`, `discount_method`, `discount_expression`, `tag_id`, `create_time`, `update_time`)
VALUES (2,'D300001','Limited-time price cut','10 off instantly when the two-person team forms',0,'FIXED_AMOUNT_OFF','10',NULL,'2025-01-01 00:00:00','2025-01-01 00:00:00');

INSERT INTO `group_buy_activity` (`id`, `activity_id`, `activity_name`, `discount_id`, `group_type`, `take_limit_count`, `target`, `valid_time`, `status`, `start_time`, `end_time`, `tag_id`, `tag_scope`, `create_time`, `update_time`)
VALUES (2,300001,'Two-person group-buy demo','D300001',1,5,2,60,1,'2025-01-01 00:00:00','2029-12-31 23:59:59',NULL,NULL,'2025-01-01 00:00:00','2025-01-01 00:00:00');

INSERT INTO `sku` (`id`, `source`, `channel`, `goods_id`, `goods_name`, `original_price`, `create_time`, `update_time`)
VALUES (2,'s01','c01','9890002','Two-person group-buy kit',120.00,'2025-01-01 00:00:00','2025-01-01 00:00:00');

INSERT INTO `sc_sku_activity` (`id`, `source`, `channel`, `activity_id`, `goods_id`, `create_time`, `update_time`)
VALUES (2,'s01','c01',300001,'9890002','2025-01-01 00:00:00','2025-01-01 00:00:00');
