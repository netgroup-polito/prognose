import React from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Text } from '@mantine/core';
import { IconCalendarEvent } from '@tabler/icons-react';
import classes from './MyBookings.module.css';
import { describeDuration, formatBookingRange } from '../../../utils/bookingTime';

const BookingRow = ({ booking, isUpcoming, now, onViewInCalendar }) => {
  const { t } = useTranslation();

  return (
    <li className={isUpcoming ? classes.bookingRow : `${classes.bookingRow} ${classes.pastRow}`}>
      <div className={classes.shrinkable}>
        <Text fw={600} c="inherit">
          {booking.resourceName}
        </Text>
        <Text size="sm" c="dimmed" className={classes.wrapAnywhere}>
          {booking.title}
        </Text>
      </div>

      <div className={classes.shrinkable}>
        <Text size="sm" c="inherit">
          {formatBookingRange(booking.start, booking.end)}
        </Text>
        <Text size="sm" c="dimmed">
          {isUpcoming
            ? t('myBookings.startsIn', { duration: describeDuration(booking.start.getTime() - now.getTime(), t) })
            : booking.operatingSystem || ''}
        </Text>
      </div>

      <div className={classes.rowAction}>
        {isUpcoming && (
          <Button
            variant="default"
            size="compact-sm"
            leftSection={<IconCalendarEvent size={14} />}
            onClick={() => onViewInCalendar(booking)}
          >
            {t('myBookings.viewInCalendar')}
          </Button>
        )}
      </div>
    </li>
  );
};

export default BookingRow;
