import React from 'react';
import { useTranslation } from 'react-i18next';
import { Center, Group, ScrollArea, Text, ThemeIcon } from '@mantine/core';
import { IconCalendarEvent } from '@tabler/icons-react';
import { formatDate } from '../../utils/dateUtils';
import classes from './Dashboard.module.css';

const LIST_HEIGHT_IN_PIXELS = 300;

const UpcomingReservations = ({ reservations }) => {
  const { t } = useTranslation();

  if (!reservations || reservations.length === 0) {
    return (
      <Center h={200}>
        <Text c="dimmed">{t('upcomingReservations.noUpcomingBookings')}</Text>
      </Center>
    );
  }

  return (
    <ScrollArea.Autosize mah={LIST_HEIGHT_IN_PIXELS}>
      {reservations.map((reservation) => (
        <Group key={reservation.id} align="flex-start" wrap="nowrap" className={classes.listRow}>
          <ThemeIcon radius="xl" size="lg" variant="light">
            <IconCalendarEvent size={18} />
          </ThemeIcon>
          <div>
            <Text fw={500}>{reservation.title}</Text>
            <Text size="sm">{reservation.resourceName}</Text>
            <Text size="sm" c="dimmed">
              {t('upcomingReservations.date')}: {formatDate(reservation.start)}
            </Text>
            <Text size="sm" c="dimmed">
              {t('upcomingReservations.user')}: {reservation.userName || t('upcomingReservations.na')}
            </Text>
          </div>
        </Group>
      ))}
    </ScrollArea.Autosize>
  );
};

export default UpcomingReservations;
