ALTER TABLE `pipeline` ADD COLUMN `rollout_strategy` varchar(32) DEFAULT NULL;
ALTER TABLE `pipeline` ADD COLUMN `rollout_state` text DEFAULT NULL;
