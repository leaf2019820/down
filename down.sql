/*
 Navicat Premium Data Transfer

 Source Server         : MySQL密码123456
 Source Server Type    : MySQL
 Source Server Version : 80041
 Source Host           : localhost:3306
 Source Schema         : down

 Target Server Type    : MySQL
 Target Server Version : 80041
 File Encoding         : 65001

 Date: 10/06/2025 00:00:31
*/

SET NAMES utf8mb4;
SET FOREIGN_KEY_CHECKS = 0;

-- ----------------------------
-- Table structure for cleanup_logs
-- ----------------------------
DROP TABLE IF EXISTS `cleanup_logs`;
CREATE TABLE `cleanup_logs`  (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `file_path` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `file_size` bigint NULL DEFAULT NULL,
  `task_id` varchar(36) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NULL DEFAULT NULL,
  `reason` enum('过期','用户删除','系统清理') CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `cleaned_at` datetime(3) NULL DEFAULT NULL,
  PRIMARY KEY (`id`) USING BTREE
) ENGINE = InnoDB CHARACTER SET = utf8mb4 COLLATE = utf8mb4_unicode_ci ROW_FORMAT = Dynamic;

-- ----------------------------
-- Records of cleanup_logs
-- ----------------------------

-- ----------------------------
-- Table structure for download_tasks
-- ----------------------------
DROP TABLE IF EXISTS `download_tasks`;
CREATE TABLE `download_tasks`  (
  `id` varchar(36) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `user_id` bigint UNSIGNED NULL DEFAULT NULL,
  `url` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `filename` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `file_path` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `original_filename` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NULL,
  `file_size` bigint NULL DEFAULT 0,
  `status` enum('下载中','已完成','下载失败','已取消') CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NULL DEFAULT '下载中',
  `progress` bigint NULL DEFAULT 0,
  `speed` double NULL DEFAULT 0,
  `created_at` datetime(3) NULL DEFAULT NULL,
  `completed_at` datetime(3) NULL DEFAULT NULL,
  PRIMARY KEY (`id`) USING BTREE,
  INDEX `fk_download_tasks_user`(`user_id` ASC) USING BTREE,
  CONSTRAINT `fk_download_tasks_user` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE = InnoDB CHARACTER SET = utf8mb4 COLLATE = utf8mb4_unicode_ci ROW_FORMAT = Dynamic;

-- ----------------------------
-- Records of download_tasks
-- ----------------------------
INSERT INTO `download_tasks` VALUES ('04c6883f-c406-46db-aeb6-50b245fcfb04', NULL, 'https://alist.rxstore24.cc/d/%E6%9C%AC%E6%9C%BA/.bash_history?sign=Pp0dtq9cwEgatZeIzUnfw-KVQlcLAUD9ubGZSXtdJmo=:0', '.bash_history', 'downloads\\.bash_history', '.bash_history', 0, '已取消', 100, 0, '2025-06-09 22:19:50.621', NULL);
INSERT INTO `download_tasks` VALUES ('0ec4c721-f3a3-4520-98f1-3151f53ff941', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'downloads\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 5, 0, '2025-06-09 22:13:02.824', NULL);
INSERT INTO `download_tasks` VALUES ('1fc8c843-9dba-47ed-aaf6-66e9d37d2e9b', 1, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'data\\users\\2843562426\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 4, 0, '2025-06-09 23:36:13.473', NULL);
INSERT INTO `download_tasks` VALUES ('481fcd48-798e-41e0-b04b-88a62f018f80', NULL, 'https://image.baidu.com/search/detail?ct=503316480&z=0&tn=baiduimagedetail&ipn=d&cl=2&cm=1&sc=0&lm=-1&ie=utf8&pn=0&rn=1&di=7498023338351001601&ln=0&word=%E6%8B%9B%E8%81%98%E5%9B%BE%E7%89%87&os=393777929,43806179&cs=2939975588,3061423609&objurl=http%3A%2F%2Fp3-pc-sign.douyinpic.com%2Ftos-cn-i-0813c001%2Fo432AzoE1AfIALOtAgF52ClBFD9vfAzWhIsCA0%7Etplv-dy-aweme-images%3Aq75.webp&bdtype=0&simid=2939975588,3061423609&pi=0&adpicid=0&timingneed=&spn=0&is=393777929,43806179&lid=12448845437681549312', 'download-dab81cef.bin', 'downloads\\download-dab81cef.bin', 'download-dab81cef.bin', 0, '已取消', 100, 0, '2025-06-09 22:20:22.382', NULL);
INSERT INTO `download_tasks` VALUES ('4bda4ca1-c10a-4797-a7a1-ca8937d393ae', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64(2).msi', 'downloads\\node-v22.16.0-x64(2).msi', 'node-v22.16.0-x64.msi', 0, '已取消', 3, 0, '2025-06-09 22:17:29.980', NULL);
INSERT INTO `download_tasks` VALUES ('4d03e840-e0e9-4c62-b96d-93f2e9184dab', NULL, 'https://alist.rxstore24.cc/d/%E9%98%BF%E9%87%8C%E4%BA%91%E7%9B%98/%E9%93%BE%E6%8E%A5.txt?sign=HGboUa8p6qC-msXHj0jEYn5vmsHSOH4Ba-8pNDIm2NI=:0', '链接.txt', 'downloads\\链接.txt', '链接.txt', 0, '已取消', 0, 0, '2025-06-09 22:19:19.684', NULL);
INSERT INTO `download_tasks` VALUES ('4d547c39-a9a5-4816-bbcb-0e30b9d04206', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64(1).msi', 'downloads\\node-v22.16.0-x64(1).msi', 'node-v22.16.0-x64.msi', 0, '已取消', 6, 0, '2025-06-09 22:55:13.939', NULL);
INSERT INTO `download_tasks` VALUES ('4f2857f4-636d-4a40-ade6-217bf01d960d', NULL, 'https://alist.rxstore24.cc/d/%E4%B8%83%E7%89%9B%E4%BA%91OSS/test/1panel?sign=ppVmJm3GSiDUx_6VusvHvQWFQQlYYWSkGmvbDCA9NcA=:0', 'download-5336c2d9.bin', 'downloads\\download-5336c2d9.bin', 'download-5336c2d9.bin', 0, '已取消', 100, 0, '2025-06-09 22:19:02.283', NULL);
INSERT INTO `download_tasks` VALUES ('511b780b-8eb0-4e95-a621-465f66739fde', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'downloads\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 1, 0, '2025-06-09 22:13:24.207', NULL);
INSERT INTO `download_tasks` VALUES ('5276bb28-9b65-45b8-a919-d22d85428d83', NULL, 'https://alist.rxstore24.cc/d/%E6%9C%AC%E6%9C%BA/.bash_history?sign=Pp0dtq9cwEgatZeIzUnfw-KVQlcLAUD9ubGZSXtdJmo=:0', '.bash_history', 'downloads\\.bash_history', '.bash_history', 0, '已取消', 100, 0, '2025-06-09 22:34:36.660', NULL);
INSERT INTO `download_tasks` VALUES ('5cc232ac-128f-4ccf-9254-3799f4d3e907', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64(2).msi', 'downloads\\node-v22.16.0-x64(2).msi', 'node-v22.16.0-x64.msi', 0, '已取消', 3, 0, '2025-06-09 22:17:53.985', NULL);
INSERT INTO `download_tasks` VALUES ('743127f6-82b4-4770-8379-2242dd34b092', 1, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'data\\users\\2843562426\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 8, 0, '2025-06-09 23:39:05.278', NULL);
INSERT INTO `download_tasks` VALUES ('7671241d-44b7-46d0-84a1-9d837b4b2d39', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'downloads\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 2, 0, '2025-06-09 22:13:24.219', NULL);
INSERT INTO `download_tasks` VALUES ('8b10e631-7df3-4199-8a73-4bcb373a5ef0', NULL, 'https://alist.rxstore24.cc/d/%E6%9C%AC%E6%9C%BA/.bash_history?sign=Pp0dtq9cwEgatZeIzUnfw-KVQlcLAUD9ubGZSXtdJmo=:0', '.bash_history', 'downloads\\.bash_history', '.bash_history', 0, '已取消', 100, 0, '2025-06-09 22:23:22.438', NULL);
INSERT INTO `download_tasks` VALUES ('930c6896-b564-4189-9034-fe459f658753', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'downloads\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 62, 0, '2025-06-09 22:21:11.218', NULL);
INSERT INTO `download_tasks` VALUES ('94e5454d-4884-4cf4-9b36-0043a0b0d13e', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64(1).msi', 'downloads\\node-v22.16.0-x64(1).msi', 'node-v22.16.0-x64.msi', 0, '已取消', 3, 0, '2025-06-09 22:17:29.970', NULL);
INSERT INTO `download_tasks` VALUES ('9b8af9ab-14c7-47f8-b6cf-84ceeecbf22d', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'downloads\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 1, 0, '2025-06-09 22:55:28.077', NULL);
INSERT INTO `download_tasks` VALUES ('9eee7347-d620-40ac-843c-eb02adbec4ac', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'downloads\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 2, 0, '2025-06-09 22:13:24.226', NULL);
INSERT INTO `download_tasks` VALUES ('ac1d24f7-0b92-4ae5-9e36-25ef04fd90a0', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'downloads\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 9, 0, '2025-06-09 23:36:04.341', NULL);
INSERT INTO `download_tasks` VALUES ('c1fd7724-bae8-4fdf-808b-bf246437cf8b', 1, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'data\\users\\2843562426\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 94, 0, '2025-06-09 23:29:07.516', NULL);
INSERT INTO `download_tasks` VALUES ('c41b9213-50e8-486e-8960-8015bc207e40', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'downloads\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 2, 0, '2025-06-09 22:13:24.223', NULL);
INSERT INTO `download_tasks` VALUES ('c59eb70a-37ad-43a5-86a0-9482aba9057c', 1, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'data\\users\\2843562426\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 0, 0, '2025-06-09 23:46:22.782', NULL);
INSERT INTO `download_tasks` VALUES ('c687f45b-963a-43f2-a2d4-38aa59a55a5d', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'downloads\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 2, 0, '2025-06-09 22:17:53.970', NULL);
INSERT INTO `download_tasks` VALUES ('e24073f5-f3a7-4fc4-affc-1a0081b12ec9', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 'downloads\\node-v22.16.0-x64.msi', 'node-v22.16.0-x64.msi', 0, '已取消', 5, 0, '2025-06-09 23:46:36.902', NULL);
INSERT INTO `download_tasks` VALUES ('ed8b09bf-be50-4192-854b-d266fd0880d4', NULL, 'https://alist.rxstore24.cc/d/%E4%B8%83%E7%89%9B%E4%BA%91OSS/%E6%95%99%E7%A8%8B.pdf?sign=LVC36QjTZIEHdKjeBTH2I2h7JW6Q3ffhSnexPtBO5xY=:0', '教程.pdf', 'downloads\\教程.pdf', '教程.pdf', 0, '已取消', 100, 0, '2025-06-09 22:18:37.589', NULL);
INSERT INTO `download_tasks` VALUES ('f0d46f17-186a-4de8-adc4-cdf27cc01317', NULL, 'https://nodejs.org/dist/v22.16.0/node-v22.16.0-x64.msi', 'node-v22.16.0-x64(1).msi', 'downloads\\node-v22.16.0-x64(1).msi', 'node-v22.16.0-x64.msi', 0, '已取消', 2, 0, '2025-06-09 22:17:53.980', NULL);
INSERT INTO `download_tasks` VALUES ('f8c9f552-3535-4af8-b84e-fc6013b98da2', NULL, 'https://alist.rxstore24.cc/d/%E6%9C%AC%E6%9C%BA/.bash_history?sign=Pp0dtq9cwEgatZeIzUnfw-KVQlcLAUD9ubGZSXtdJmo=:0', '.bash_history', 'downloads\\.bash_history', '.bash_history', 0, '已取消', 100, 0, '2025-06-09 22:19:35.039', NULL);

-- ----------------------------
-- Table structure for settings
-- ----------------------------
DROP TABLE IF EXISTS `settings`;
CREATE TABLE `settings`  (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `setting_key` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `setting_value` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `description` text CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NULL,
  `updated_at` datetime(3) NULL DEFAULT NULL,
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE INDEX `idx_settings_setting_key`(`setting_key` ASC) USING BTREE
) ENGINE = InnoDB AUTO_INCREMENT = 5 CHARACTER SET = utf8mb4 COLLATE = utf8mb4_unicode_ci ROW_FORMAT = Dynamic;

-- ----------------------------
-- Records of settings
-- ----------------------------
INSERT INTO `settings` VALUES (1, 'file_retention_hours', '24', '文件保留时间(小时)', '2025-06-09 21:16:39.250');
INSERT INTO `settings` VALUES (2, 'max_file_size_mb', '2048', '最大允许文件大小(MB)', '2025-06-09 21:16:39.252');
INSERT INTO `settings` VALUES (3, 'max_concurrent_downloads', '5', '最大并发下载数', '2025-06-09 21:16:39.253');
INSERT INTO `settings` VALUES (4, 'cleanup_interval_minutes', '60', '清理任务执行间隔(分钟)', '2025-06-09 21:16:39.255');

-- ----------------------------
-- Table structure for users
-- ----------------------------
DROP TABLE IF EXISTS `users`;
CREATE TABLE `users`  (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `email` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `username` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `password` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `is_active` tinyint(1) NULL DEFAULT 1,
  `created_at` datetime(3) NULL DEFAULT NULL,
  `updated_at` datetime(3) NULL DEFAULT NULL,
  PRIMARY KEY (`id`) USING BTREE,
  UNIQUE INDEX `idx_email`(`email`(255) ASC) USING BTREE
) ENGINE = InnoDB AUTO_INCREMENT = 1 CHARACTER SET = utf8mb4 COLLATE = utf8mb4_unicode_ci ROW_FORMAT = Dynamic;

-- ----------------------------
-- Records of users
-- ----------------------------
INSERT INTO `users` VALUES (1, '2843562426@qq.com', '2843562426', '$2a$10$UVX8jIRjmIUboZf/2JQVhOf4tnAPoapLuv0rpPVKJah7OCzo7MLo6', 1, '2025-06-09 23:28:56.377', '2025-06-09 23:28:56.377');

-- ----------------------------
-- Table structure for verification_codes
-- ----------------------------
DROP TABLE IF EXISTS `verification_codes`;
CREATE TABLE `verification_codes`  (
  `id` bigint UNSIGNED NOT NULL AUTO_INCREMENT,
  `email` varchar(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `code` varchar(10) CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci NOT NULL,
  `is_used` tinyint(1) NULL DEFAULT 0,
  `expires_at` datetime(3) NOT NULL,
  `created_at` datetime(3) NULL DEFAULT NULL,
  PRIMARY KEY (`id`) USING BTREE,
  INDEX `idx_verification_codes_email`(`email` ASC) USING BTREE
) ENGINE = InnoDB AUTO_INCREMENT = 1 CHARACTER SET = utf8mb4 COLLATE = utf8mb4_unicode_ci ROW_FORMAT = Dynamic;

-- ----------------------------
-- Records of verification_codes
-- ----------------------------
INSERT INTO `verification_codes` VALUES (1, '2843562426@qq.com', '188651', 0, '2025-06-09 22:07:59.454', '2025-06-09 21:52:59.454');
INSERT INTO `verification_codes` VALUES (2, '2843562426@qq.com', '177651', 0, '2025-06-09 23:16:06.130', '2025-06-09 23:01:06.130');
INSERT INTO `verification_codes` VALUES (3, '2843562426@qq.com', '344525', 0, '2025-06-09 23:29:37.450', '2025-06-09 23:14:37.450');
INSERT INTO `verification_codes` VALUES (4, '2843562426@qq.com', '685416', 0, '2025-06-09 23:32:48.430', '2025-06-09 23:17:48.430');
INSERT INTO `verification_codes` VALUES (5, '2843562426@qq.com', '900497', 0, '2025-06-09 23:41:48.641', '2025-06-09 23:26:48.641');
INSERT INTO `verification_codes` VALUES (6, '2843562426@qq.com', '586014', 1, '2025-06-09 23:43:19.596', '2025-06-09 23:28:19.596');

SET FOREIGN_KEY_CHECKS = 1;
