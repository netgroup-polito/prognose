import React from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Button, Group, Paper, Text, Title } from '@mantine/core';
import { IconAlertTriangle, IconBan, IconCalendarEvent } from '@tabler/icons-react';
import BookingSlotRail from './BookingSlotRail';
import ConnectionInstructions from './ConnectionInstructions';
import classes from './MyBookings.module.css';
import { ResourceStatus } from '../../../services/resourceService';
import { BOOKING_PHASES, derivePhase } from '../../../utils/bookingPhase';
import { describeDuration } from '../../../utils/bookingTime';
import { buildConnectionInstructions } from '../../../utils/connectionInstructions';
import { parseSpecs } from '../../../utils/specParser';

const PHASE_LABEL_KEYS = {
  [BOOKING_PHASES.IN_PROGRESS]: 'myBookings.phaseInProgress',
  [BOOKING_PHASES.READY]: 'myBookings.phaseReady'
};

const DetailRow = ({ label, children }) => (
  <>
    <Text component="dt" size="sm" c="dimmed" pt={2}>
      {label}
    </Text>
    <dd>{children}</dd>
  </>
);

const CurrentBookingPanel = ({ booking, resource, typeName, sshKeys, now, onViewInCalendar }) => {
  const { t } = useTranslation();
  const specs = parseSpecs(resource ? resource.specs : '');
  const phase = derivePhase(booking, now);
  const instructions = buildConnectionInstructions({ booking, typeName, specs });
  const resourceName = booking.resourceName || (resource && resource.name);
  const isUnderMaintenance = resource && resource.status === ResourceStatus.MAINTENANCE;
  const isUnavailable = resource && resource.status === ResourceStatus.UNAVAILABLE;
  const headingId = `current-booking-${booking.id}`;

  return (
    <Paper
      component="article"
      withBorder
      radius="md"
      p={{ base: 'md', sm: 'lg' }}
      className={classes.panel}
      aria-labelledby={headingId}
    >
      {(isUnderMaintenance || isUnavailable) && (
        <Alert
          variant="light"
          color={isUnavailable ? 'red' : 'yellow'}
          icon={isUnavailable ? <IconBan size={18} /> : <IconAlertTriangle size={18} />}
        >
          {t(isUnavailable ? 'myBookings.machineUnavailable' : 'myBookings.machineInMaintenance', {
            name: resourceName
          })}
        </Alert>
      )}

      <Group justify="space-between" align="flex-start" gap="xs">
        <div className={classes.shrinkable}>
          <Title order={2} size="h3" id={headingId}>
            {resourceName}
          </Title>
          <Text c="dimmed">{booking.title}</Text>
        </div>
        <div className={classes.status}>
          <span className={classes.statusLine}>
            <span className={classes.statusDot} aria-hidden="true" />
            <Text span fw={600}>
              {t(PHASE_LABEL_KEYS[phase] || 'myBookings.phaseInProgress')}
            </Text>
          </span>
          <Text size="sm" c="dimmed">
            {t('myBookings.endsIn', { duration: describeDuration(booking.end.getTime() - now.getTime(), t) })}
          </Text>
        </div>
      </Group>

      <BookingSlotRail booking={booking} now={now} />

      <dl className={classes.details}>
        <DetailRow label={t('myBookings.connectLabel')}>
          <ConnectionInstructions instructions={instructions} sshKeys={sshKeys} />
        </DetailRow>
        {booking.operatingSystem && (
          <DetailRow label={t('myBookings.operatingSystemLabel')}>
            <Text>{booking.operatingSystem}</Text>
          </DetailRow>
        )}
        {resource && resource.location && (
          <DetailRow label={t('myBookings.locationLabel')}>
            <Text>{resource.location}</Text>
          </DetailRow>
        )}
      </dl>

      <div>
        <Button
          variant="default"
          leftSection={<IconCalendarEvent size={16} />}
          onClick={() => onViewInCalendar(booking)}
        >
          {t('myBookings.viewInCalendar')}
        </Button>
      </div>
    </Paper>
  );
};

export default CurrentBookingPanel;
