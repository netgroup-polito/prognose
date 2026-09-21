import React from 'react';
import { useTranslation } from 'react-i18next';
import { Loader, Text } from '@mantine/core';
import { AVAILABILITY } from '../../../utils/bookingAvailability';
import { formatBookingRange } from '../../../utils/bookingTime';
import classes from '../BookingForm.module.css';

const MAXIMUM_LISTED_CONFLICTS = 3;

const AvailabilityNotice = ({ status, conflicts, currentUserId }) => {
  const { t } = useTranslation();
  if (status === AVAILABILITY.INCOMPLETE) return null;

  const describeOwner = (booking) =>
    booking.userId === currentUserId ? t('timeline.you') : booking.userName || t('timeline.unknownUser');

  const listedConflicts = conflicts.slice(0, MAXIMUM_LISTED_CONFLICTS);
  const hiddenConflictCount = conflicts.length - listedConflicts.length;

  return (
    <div role="status" aria-live="polite" className={classes.availability}>
      {status === AVAILABILITY.CHECKING ? (
        <Loader size={12} mt={6} />
      ) : (
        <span aria-hidden="true" className={classes.availabilityMarker} data-status={status} />
      )}
      <div className={classes.sectionBody}>
        <Text size="sm" fw={600}>
          {t(`bookingForm.availability.${status}`)}
        </Text>
        {status === AVAILABILITY.BUSY && conflicts.length === 0 && (
          <Text size="sm" c="dimmed">
            {t('bookingForm.availability.busyElsewhere')}
          </Text>
        )}
        {status === AVAILABILITY.BUSY && conflicts.length > 0 && (
          <ul className={classes.plainList}>
            {listedConflicts.map((booking) => (
              <Text component="li" size="sm" c="dimmed" key={booking.id}>
                {t('bookingForm.availability.conflictLine', {
                  owner: describeOwner(booking),
                  resource: booking.resourceName,
                  period: formatBookingRange(booking.start, booking.end)
                })}
              </Text>
            ))}
            {hiddenConflictCount > 0 && (
              <Text component="li" size="sm" c="dimmed">
                {t('bookingForm.availability.moreConflicts', { count: hiddenConflictCount })}
              </Text>
            )}
          </ul>
        )}
      </div>
    </div>
  );
};

export default AvailabilityNotice;
