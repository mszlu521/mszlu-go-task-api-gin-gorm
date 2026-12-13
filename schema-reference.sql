-- Reference schema for comparing against GORM AutoMigrate output.
-- The lesson asks you to inspect the schema created by GORM; this file is not
-- a required setup step and must only be used with the course's empty lab DB.

CREATE TABLE `tasks` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `title` varchar(120) NOT NULL,
  `done` boolean NOT NULL DEFAULT false,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE `task_events` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `task_id` bigint unsigned NOT NULL,
  `action` varchar(32) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `ux_task_action` (`task_id`, `action`),
  CONSTRAINT `fk_task_events_task` FOREIGN KEY (`task_id`)
    REFERENCES `tasks` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
