import React from 'react';
import { useTranslation } from 'react-i18next';
import { Group, Text } from '@mantine/core';
import moment from 'moment';
import classes from './MyBookings.module.css';
import { computeElapsedPercent } from '../../../utils/bookingPhase';
import { describeDuration } from '../../../utils/bookingTime';

const BookingSlotRail = ({ booking, now }) => {
  const { t } = useTranslation();
  const elapsedPercent = computeElapsedPercent(booking, now);
  const remainingText = t('myBookings.endsIn', {
    duration: describeDuration(booking.end.getTime() - now.getTime(), t)
  });

  return (
    <div>
      <div
        role="progressbar"
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(elapsedPercent)}
        aria-valuetext={remainingText}
        className={classes.rail}
      >
        <div className={classes.railTrack}>
          <div className={classes.railFill} style={{ width: `${elapsedPercent}%` }} />
        </div>
        <div className={classes.railMarker} style={{ left: `${elapsedPercent}%` }} aria-hidden="true" />
      </div>

      <Group justify="space-between" gap="md" mt={6}>
        <Text size="sm" c="dimmed">
          {t('myBookings.startedAt', { time: moment(booking.start).format('ddd D MMM HH:mm') })}
        </Text>
        <Text size="sm" c="dimmed" ta="right">
          {t('myBookings.endsAt', { time: moment(booking.end).format('ddd D MMM HH:mm') })}
        </Text>
      </Group>
    </div>
  );
};

export default BookingSlotRail;
