import React from 'react';
import { useTranslation } from 'react-i18next';
import { Link as RouterLink } from 'react-router-dom';
import {
  ActionIcon,
  Box,
  Button,
  Center,
  Divider,
  Group,
  Indicator,
  Popover,
  ScrollArea,
  Stack,
  Text,
  Title,
  Tooltip,
  UnstyledButton
} from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { IconBell, IconChecks, IconTrash } from '@tabler/icons-react';
import { useNotification } from '../../hooks/useNotification';
import { NotificationTypeIcon } from './notificationTypes';
import classes from './Notifications.module.css';

const MILLISECONDS_PER_MINUTE = 60 * 1000;

const NotificationMenu = () => {
  const { t } = useTranslation();
  const [isOpen, popover] = useDisclosure(false);
  const { notifications, unreadNotifications, markAsRead, markAllAsRead, removeNotification, loading, error, refresh } =
    useNotification();

  const formatTimeAgo = (timestamp) => {
    if (!timestamp) return t('notificationMenu.unknownDate');
    const notificationTime = new Date(timestamp);
    if (Number.isNaN(notificationTime.getTime())) return t('notificationMenu.invalidDate');

    const minutes = Math.floor((Date.now() - notificationTime.getTime()) / MILLISECONDS_PER_MINUTE);
    const hours = Math.floor(minutes / 60);
    const days = Math.floor(hours / 24);

    if (days > 0) return `${days} ${t(days === 1 ? 'notificationMenu.dayAgo' : 'notificationMenu.daysAgo')}`;
    if (hours > 0) return `${hours} ${t(hours === 1 ? 'notificationMenu.hourAgo' : 'notificationMenu.hoursAgo')}`;
    if (minutes > 0) return `${minutes} ${t(minutes === 1 ? 'notificationMenu.minuteAgo' : 'notificationMenu.minutesAgo')}`;
    return t('notificationMenu.justNow');
  };

  const renderBody = () => {
    if (loading && notifications.length === 0) {
      return (
        <Center p="xl">
          <Text c="dimmed">{t('notificationMenu.loadingNotifications')}</Text>
        </Center>
      );
    }
    if (error) {
      return (
        <Stack align="center" gap="xs" p="xl">
          <Text c="red">{t('notificationMenu.errorLoadingNotifications')}</Text>
          <Button variant="subtle" size="xs" onClick={refresh}>
            {t('notificationMenu.tryAgain')}
          </Button>
        </Stack>
      );
    }
    if (notifications.length === 0) {
      return (
        <Center p="xl">
          <Text c="dimmed">{t('notificationMenu.noNotifications')}</Text>
        </Center>
      );
    }
    return (
      <ScrollArea.Autosize mah={400}>
        {notifications.map((notification) => (
          <div
            key={notification.id}
            className={notification.read ? classes.menuItem : `${classes.menuItem} ${classes.unread}`}
          >
            <UnstyledButton
              className={classes.menuItemBody}
              onClick={() => !notification.read && markAsRead(notification.id)}
            >
              <NotificationTypeIcon type={notification.type} />
              <Box miw={0}>
                <Text size="sm" fw={notification.read ? 400 : 600}>
                  {notification.message}
                </Text>
                <Text size="xs" c="dimmed">
                  {formatTimeAgo(notification.createdAt)}
                </Text>
              </Box>
            </UnstyledButton>
            <Tooltip label={t('notificationMenu.deleteNotification')}>
              <ActionIcon
                variant="subtle"
                color="gray"
                aria-label={t('notificationMenu.deleteNotification')}
                onClick={() => removeNotification(notification.id)}
              >
                <IconTrash size={16} />
              </ActionIcon>
            </Tooltip>
          </div>
        ))}
      </ScrollArea.Autosize>
    );
  };

  return (
    <Popover opened={isOpen} onChange={popover.set} position="bottom-end" width={360} shadow="md">
      <Tooltip label={t('notificationMenu.notifications')}>
        <Popover.Target>
          <Indicator
            label={unreadNotifications.length}
            disabled={unreadNotifications.length === 0}
            color="red"
            size={16}
            offset={6}
          >
            <ActionIcon
              variant="subtle"
              color="gray"
              size="lg"
              aria-label={t('notificationMenu.notifications')}
              onClick={popover.toggle}
            >
              <IconBell size={20} />
            </ActionIcon>
          </Indicator>
        </Popover.Target>
      </Tooltip>

      <Popover.Dropdown p={0}>
        <Group justify="space-between" p="sm">
          <Title order={2} size="h5">
            {t('notificationMenu.notifications')}
          </Title>
          {unreadNotifications.length > 0 && (
            <Button variant="subtle" size="compact-sm" leftSection={<IconChecks size={16} />} onClick={markAllAsRead}>
              {t('notificationMenu.markAllAsRead')}
            </Button>
          )}
        </Group>
        <Divider />
        {renderBody()}
        {notifications.length > 0 && (
          <>
            <Divider />
            <Center p={6}>
              <Button component={RouterLink} to="/notifications" variant="subtle" size="compact-sm" onClick={popover.close}>
                {t('notificationMenu.viewAllNotifications')}
              </Button>
            </Center>
          </>
        )}
      </Popover.Dropdown>
    </Popover>
  );
};

export default NotificationMenu;
