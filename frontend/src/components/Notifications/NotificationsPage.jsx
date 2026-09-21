import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Alert, Badge, Button, Center, Group, Loader, Menu, Paper, Stack, Tabs, Text, Title, Tooltip } from '@mantine/core';
import { IconChecks, IconFilter, IconTrash } from '@tabler/icons-react';
import { useNotification } from '../../hooks/useNotification';
import { NotificationTypeIcon, getNotificationColor, normalizeNotificationType } from './notificationTypes';
import classes from './Notifications.module.css';

const TYPE_FILTERS = [
  { type: 'all', labelKey: 'notificationsPage.allTypes' },
  { type: 'info', labelKey: 'notificationsPage.information' },
  { type: 'success', labelKey: 'notificationsPage.success' },
  { type: 'warning', labelKey: 'notificationsPage.warnings' },
  { type: 'error', labelKey: 'notificationsPage.errors' }
];

const TYPE_BADGE_LABEL_KEYS = {
  info: 'common.information',
  success: 'common.success',
  warning: 'common.warning',
  error: 'common.error'
};

const byUnreadThenNewest = (first, second) => {
  if (first.read !== second.read) return first.read ? 1 : -1;
  return new Date(second.createdAt) - new Date(first.createdAt);
};

const NotificationsPage = () => {
  const { t, i18n } = useTranslation();
  const { notifications, unreadNotifications, markAsRead, markAllAsRead, removeNotification, loading, error, refresh } =
    useNotification();
  const [readFilter, setReadFilter] = useState('all');
  const [typeFilter, setTypeFilter] = useState('all');

  const visibleNotifications = notifications
    .filter((notification) => readFilter === 'all' || !notification.read)
    .filter((notification) => typeFilter === 'all' || normalizeNotificationType(notification.type) === typeFilter)
    .sort(byUnreadThenNewest);

  const formatDateTime = (timestamp) => {
    const date = new Date(timestamp);
    if (!timestamp) return t('notificationsPage.unknownDate');
    if (Number.isNaN(date.getTime())) return t('notificationsPage.invalidDate');
    return date.toLocaleString(i18n.language, {
      day: '2-digit',
      month: '2-digit',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit'
    });
  };

  const selectedTypeFilter = TYPE_FILTERS.find((filter) => filter.type === typeFilter);

  const renderNotifications = () => {
    if (loading && notifications.length === 0) {
      return (
        <Center py="xl">
          <Loader />
        </Center>
      );
    }
    if (error) {
      return (
        <Alert
          color="red"
          title={t('notificationsPage.errorLoadingNotifications')}
        >
          <Text size="sm">{error}</Text>
          <Button variant="default" size="xs" mt="sm" onClick={refresh}>
            {t('notificationsPage.tryAgain')}
          </Button>
        </Alert>
      );
    }
    if (visibleNotifications.length === 0) {
      return (
        <Paper withBorder p="xl" ta="center">
          <Text c="dimmed">{t('notificationsPage.noNotificationsToDisplay')}</Text>
        </Paper>
      );
    }
    return (
      <Stack gap="sm">
        {visibleNotifications.map((notification) => (
          <Paper
            key={notification.id}
            withBorder
            p="md"
            className={notification.read ? classes.card : `${classes.card} ${classes.unreadCard}`}
          >
            <Group align="flex-start" wrap="nowrap" gap="md">
              <NotificationTypeIcon type={notification.type} size={24} />
              <Stack gap="xs" flex={1} miw={0}>
                <Text fw={notification.read ? 400 : 600}>{notification.message}</Text>
                <Group justify="space-between" gap="xs">
                  <Group gap="sm">
                    <Badge variant="light" color={getNotificationColor(notification.type)}>
                      {t(TYPE_BADGE_LABEL_KEYS[normalizeNotificationType(notification.type)])}
                    </Badge>
                    <Text size="sm" c="dimmed">
                      {formatDateTime(notification.createdAt)}
                    </Text>
                  </Group>
                  <Group gap="xs">
                    {!notification.read && (
                      <Button variant="subtle" size="compact-sm" onClick={() => markAsRead(notification.id)}>
                        {t('notificationsPage.markAsRead')}
                      </Button>
                    )}
                    <Tooltip label={t('notificationMenu.deleteNotification')}>
                      <ActionIcon
                        variant="subtle"
                        color="red"
                        aria-label={t('notificationMenu.deleteNotification')}
                        onClick={() => removeNotification(notification.id)}
                      >
                        <IconTrash size={16} />
                      </ActionIcon>
                    </Tooltip>
                  </Group>
                </Group>
              </Stack>
            </Group>
          </Paper>
        ))}
      </Stack>
    );
  };

  return (
    <div className={classes.page}>
      <Title order={1} size="h2" mb="md">
        {t('notificationsPage.title')}
      </Title>

      <Group justify="space-between" align="flex-end" mb="lg" gap="sm">
        <Tabs value={readFilter} onChange={(value) => value && setReadFilter(value)}>
          <Tabs.List>
            <Tabs.Tab value="all" rightSection={<Text span size="sm" c="dimmed">{notifications.length}</Text>}>
              {t('notificationsPage.all')}
            </Tabs.Tab>
            <Tabs.Tab value="unread" rightSection={<Text span size="sm" c="dimmed">{unreadNotifications.length}</Text>}>
              {t('notificationsPage.unread')}
            </Tabs.Tab>
          </Tabs.List>
        </Tabs>

        <Group gap="xs">
          <Menu position="bottom-end">
            <Menu.Target>
              <Button
                variant="default"
                size="sm"
                leftSection={<IconFilter size={16} />}
                aria-label={t('notificationsPage.filterByType')}
              >
                {t(selectedTypeFilter.labelKey)}
              </Button>
            </Menu.Target>
            <Menu.Dropdown>
              {TYPE_FILTERS.map(({ type, labelKey }) => (
                <Menu.Item
                  key={type}
                  leftSection={type === 'all' ? null : <NotificationTypeIcon type={type} size={16} />}
                  onClick={() => setTypeFilter(type)}
                  fw={type === typeFilter ? 600 : 400}
                >
                  {t(labelKey)}
                </Menu.Item>
              ))}
            </Menu.Dropdown>
          </Menu>

          {unreadNotifications.length > 0 && (
            <Button variant="default" size="sm" leftSection={<IconChecks size={16} />} onClick={markAllAsRead}>
              {t('notificationsPage.markAllAsRead')}
            </Button>
          )}
        </Group>
      </Group>

      {renderNotifications()}
    </div>
  );
};

export default NotificationsPage;
