import React from 'react';
import { IconAlertTriangle, IconCircleCheck, IconCircleX, IconInfoCircle } from '@tabler/icons-react';

const NOTIFICATION_TYPES = {
  info: { color: 'blue', Icon: IconInfoCircle },
  success: { color: 'teal', Icon: IconCircleCheck },
  warning: { color: 'yellow', Icon: IconAlertTriangle },
  error: { color: 'red', Icon: IconCircleX }
};

/**
 * Normalises a notification type sent by the backend to one of the known types.
 * @param {string} [type] - Type as received, in any letter case
 * @returns {string} One of 'info', 'success', 'warning' or 'error'
 */
export const normalizeNotificationType = (type) => {
  const lowerCaseType = String(type || '').toLowerCase();
  return NOTIFICATION_TYPES[lowerCaseType] ? lowerCaseType : 'info';
};

/**
 * Gets the Mantine colour name used for a notification type.
 * @param {string} [type] - Notification type
 * @returns {string} A Mantine colour name
 */
export const getNotificationColor = (type) => NOTIFICATION_TYPES[normalizeNotificationType(type)].color;

/**
 * Icon that shows the type of a notification in its type colour.
 * @param {Object} props
 * @param {string} [props.type] - Notification type
 * @param {number} [props.size] - Icon size in pixels
 * @returns {JSX.Element} The icon
 */
export const NotificationTypeIcon = ({ type, size = 20 }) => {
  const { color, Icon } = NOTIFICATION_TYPES[normalizeNotificationType(type)];
  return <Icon size={size} color={`var(--mantine-color-${color}-filled)`} aria-hidden="true" />;
};
