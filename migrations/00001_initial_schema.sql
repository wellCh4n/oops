-- +goose Up
CREATE TABLE IF NOT EXISTS `application` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `description` varchar(255) DEFAULT NULL,
    `icon` varchar(32) DEFAULT NULL,
    `name` varchar(255) DEFAULT NULL,
    `namespace` varchar(255) DEFAULT NULL,
    `owner` varchar(255) DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_application_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `application_build_config` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `application_name` varchar(255) DEFAULT NULL,
    `build_image` varchar(255) DEFAULT NULL,
    `docker_file_config` text,
    `environment_configs` text,
    `namespace` varchar(255) DEFAULT NULL,
    `source_type` varchar(255) DEFAULT NULL,
    `source_config` text DEFAULT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_application_build_config_app` (`namespace`, `application_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `application_environment` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `application_name` varchar(255) DEFAULT NULL,
    `environment` varchar(255) DEFAULT NULL,
    `namespace` varchar(255) DEFAULT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_application_environment_app` (`namespace`, `application_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `application_runtime_spec` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `application_name` varchar(255) DEFAULT NULL,
    `environment_configs` text,
    `health_check` text,
    `namespace` varchar(255) DEFAULT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_application_runtime_spec_app` (`namespace`, `application_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `application_service_config` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `application_name` varchar(255) DEFAULT NULL,
    `environment_configs` text,
    `internal_ports` text DEFAULT NULL,
    `namespace` varchar(255) DEFAULT NULL,
    `port` int DEFAULT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_application_service_config_app` (`namespace`, `application_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `application_expert_config` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `namespace` varchar(255) DEFAULT NULL,
    `application_name` varchar(255) DEFAULT NULL,
    `environment_configs` text,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `application_collaborator` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `namespace` varchar(255) DEFAULT NULL,
    `application_name` varchar(255) DEFAULT NULL,
    `user_id` varchar(255) DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uq_application_collaborator` (`namespace`, `application_name`, `user_id`),
    KEY `idx_application_collaborator_app` (`namespace`, `application_name`),
    KEY `idx_application_collaborator_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `application_alert_state` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `namespace` varchar(255) DEFAULT NULL,
    `application_name` varchar(255) DEFAULT NULL,
    `environment` varchar(255) DEFAULT NULL,
    `metric` varchar(32) DEFAULT NULL,
    `firing` bit(1) NOT NULL DEFAULT b'0',
    `firing_since` datetime(6) DEFAULT NULL,
    `last_notified_time` datetime(6) DEFAULT NULL,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_alert_state_target` (`namespace`(64), `application_name`(64), `environment`(64), `metric`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `domain` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `cert_mode` varchar(255) DEFAULT NULL,
    `cert_not_after` datetime(6) DEFAULT NULL,
    `cert_pem` text,
    `cert_subject` varchar(255) DEFAULT NULL,
    `description` varchar(255) DEFAULT NULL,
    `environment` varchar(255) DEFAULT NULL,
    `host` varchar(255) DEFAULT NULL,
    `https` boolean DEFAULT NULL,
    `key_pem` text,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_domain_host` (`host`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `environment` (
    `id` varchar(255) NOT NULL,
    `build_storage_class` varchar(255) DEFAULT NULL,
    `image_repository_password` varchar(255) DEFAULT NULL,
    `image_repository_url` varchar(255) DEFAULT NULL,
    `image_repository_username` varchar(255) DEFAULT NULL,
    `api_server_token` text,
    `api_server_url` varchar(255) DEFAULT NULL,
    `name` varchar(255) DEFAULT NULL,
    `work_namespace` varchar(255) DEFAULT NULL,
    `git_credential` text,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_environment_name` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `external_account` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `email` varchar(255) DEFAULT NULL,
    `provider` varchar(255) DEFAULT NULL,
    `provider_user_id` varchar(255) DEFAULT NULL,
    `user_id` varchar(255) DEFAULT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_external_account_provider_subject` (`provider`, `provider_user_id`),
    KEY `idx_external_account_provider_user` (`provider`, `user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `namespace` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `description` varchar(255) DEFAULT NULL,
    `name` varchar(255) DEFAULT NULL,
    PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `pipeline` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `namespace` varchar(255) DEFAULT NULL,
    `application_name` varchar(255) DEFAULT NULL,
    `status` varchar(255) DEFAULT NULL,
    `artifact` text,
    `environment` varchar(255) DEFAULT NULL,
    `publish_type` varchar(255) DEFAULT NULL,
    `publish_config` text DEFAULT NULL,
    `build_config` text DEFAULT NULL,
    `deploy_mode` varchar(255) DEFAULT NULL,
    `rollout_strategy` varchar(32) DEFAULT NULL,
    `rollout_state` text DEFAULT NULL,
    `operator_id` varchar(255) DEFAULT NULL,
    `message` text,
    `trigger_type` varchar(32) DEFAULT 'RELEASE',
    `rollback_from_pipeline_id` varchar(255) DEFAULT NULL,
    `finished_time` datetime(6) DEFAULT NULL,
    PRIMARY KEY (`id`),
    KEY `idx_pipeline_status` (`status`),
    KEY `idx_pipeline_app_created` (`namespace`, `application_name`, `created_time`),
    KEY `idx_pipeline_app_env_created` (`namespace`, `application_name`, `environment`, `created_time`),
    KEY `idx_pipeline_app_status_created` (`namespace`, `application_name`, `status`, `created_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS `user` (
    `id` varchar(255) NOT NULL,
    `created_time` datetime(6) DEFAULT NULL,
    `email` varchar(255) NOT NULL,
    `password` varchar(255) DEFAULT NULL,
    `role` varchar(255) DEFAULT NULL,
    `username` varchar(255) DEFAULT NULL,
    `access_token` varchar(255) DEFAULT NULL,
    `enabled` boolean NOT NULL DEFAULT 1,
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_user_access_token` (`access_token`),
    KEY `idx_user_username` (`username`),
    KEY `idx_user_email` (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
