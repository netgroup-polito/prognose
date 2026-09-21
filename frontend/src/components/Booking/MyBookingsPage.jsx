import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { Button, Center, Group, Loader, Paper, Stack, Tabs, Text, Title } from '@mantine/core';
import moment from 'moment';
import 'moment/locale/it';
import BookingForm from './BookingForm';
import BookingRow from './MyBookings/BookingRow';
import CurrentBookingPanel from './MyBookings/CurrentBookingPanel';
import classes from './MyBookings/MyBookings.module.css';
import { createEvent, fetchMyEvents } from '../../services/bookingService';
import { fetchResources } from '../../services/resourceService';
import { fetchResourceTypes } from '../../services/resourceTypeService';
import { getSshKeys } from '../../services/userService';
import useApiError from '../../hooks/useApiError';
import { BOOKING_GROUPS, classifyBooking } from '../../utils/bookingPhase';
import { resolveTypeName } from '../../utils/resourceTypes';

const CLOCK_REFRESH_MILLISECONDS = 60 * 1000;

const GROUP_ORDER = [BOOKING_GROUPS.CURRENT, BOOKING_GROUPS.UPCOMING, BOOKING_GROUPS.PAST];

const GROUP_TEXT_KEYS = {
  [BOOKING_GROUPS.CURRENT]: { tab: 'myBookings.nowTab', empty: 'myBookings.nothingNow', hint: 'myBookings.nothingNowHint' },
  [BOOKING_GROUPS.UPCOMING]: { tab: 'myBookings.upcomingTab', empty: 'myBookings.nothingUpcoming', hint: 'myBookings.nothingUpcomingHint' },
  [BOOKING_GROUPS.PAST]: { tab: 'myBookings.pastTab', empty: 'myBookings.nothingPast', hint: null }
};

const MyBookingsPage = () => {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const { withErrorHandling } = useApiError();
  const [isLoading, setIsLoading] = useState(true);
  const [bookings, setBookings] = useState([]);
  const [resources, setResources] = useState([]);
  const [resourceTypes, setResourceTypes] = useState([]);
  const [sshKeys, setSshKeys] = useState([]);
  const [selectedGroup, setSelectedGroup] = useState(null);
  const [isBookingFormOpen, setIsBookingFormOpen] = useState(false);
  const [now, setNow] = useState(() => new Date());

  useEffect(() => {
    moment.locale((i18n.language || 'it').startsWith('en') ? 'en-gb' : 'it');
  }, [i18n.language]);

  useEffect(() => {
    const clock = setInterval(() => setNow(new Date()), CLOCK_REFRESH_MILLISECONDS);
    return () => clearInterval(clock);
  }, []);

  const loadBookings = useCallback(async () => {
    setIsLoading(true);
    try {
      const [eventsData, resourcesData, typesData, keysData] = await Promise.all([
        withErrorHandling(fetchMyEvents, { errorMessage: t('errors.unableToLoadYourBookings'), showError: true }),
        withErrorHandling(() => fetchResources(), { errorMessage: t('errors.unableToLoadResourceData'), showError: true }),
        withErrorHandling(() => fetchResourceTypes(), { showError: false }),
        withErrorHandling(getSshKeys, { showError: false })
      ]);

      const knownResources = Array.isArray(resourcesData) ? resourcesData : [];
      setResources(knownResources);
      setResourceTypes(Array.isArray(typesData) ? typesData : []);
      setSshKeys(Array.isArray(keysData) ? keysData : []);
      setBookings(
        (Array.isArray(eventsData) ? eventsData : []).map((event) => ({
          ...event,
          start: new Date(event.start),
          end: new Date(event.end),
          resourceName:
            event.resourceName ||
            (knownResources.find((resource) => resource.id === event.resourceId) || {}).name ||
            t('bookingForm.unknownResource')
        }))
      );
    } finally {
      setIsLoading(false);
    }
  }, [withErrorHandling, t]);

  useEffect(() => {
    loadBookings();
  }, [loadBookings]);

  const bookingsByGroup = useMemo(() => {
    const groups = { [BOOKING_GROUPS.CURRENT]: [], [BOOKING_GROUPS.UPCOMING]: [], [BOOKING_GROUPS.PAST]: [] };
    bookings.forEach((booking) => groups[classifyBooking(booking, now)].push(booking));
    groups[BOOKING_GROUPS.CURRENT].sort((first, second) => first.end - second.end);
    groups[BOOKING_GROUPS.UPCOMING].sort((first, second) => first.start - second.start);
    groups[BOOKING_GROUPS.PAST].sort((first, second) => second.end - first.end);
    return groups;
  }, [bookings, now]);

  const activeGroup =
    selectedGroup ||
    (bookingsByGroup[BOOKING_GROUPS.CURRENT].length > 0 ? BOOKING_GROUPS.CURRENT : BOOKING_GROUPS.UPCOMING);

  const handleViewInCalendar = (booking) => {
    localStorage.setItem(
      'viewBookingInCalendar',
      JSON.stringify({ date: booking.start, id: booking.id, resourceId: booking.resourceId })
    );
    navigate('/calendar');
  };

  const handleSaveBooking = async (bookingData) => {
    const saved = await withErrorHandling(async () => {
      await createEvent(bookingData);
      setIsBookingFormOpen(false);
      await loadBookings();
      return true;
    }, {
      errorMessage: t('errors.errorCreatingBooking')
    });
    return saved === true;
  };

  const renderGroup = () => {
    const groupBookings = bookingsByGroup[activeGroup];
    const textKeys = GROUP_TEXT_KEYS[activeGroup];

    if (groupBookings.length === 0) {
      return (
        <Paper withBorder radius="md" className={classes.emptyState}>
          <Text>{t(textKeys.empty)}</Text>
          {textKeys.hint && (
            <Text size="sm" c="dimmed" mt="xs">
              {t(textKeys.hint)}
            </Text>
          )}
          {activeGroup !== BOOKING_GROUPS.PAST && (
            <Button variant="default" mt="md" onClick={() => navigate('/calendar')}>
              {t('myBookings.openCalendar')}
            </Button>
          )}
        </Paper>
      );
    }

    if (activeGroup === BOOKING_GROUPS.CURRENT) {
      return (
        <Stack gap="lg">
          {groupBookings.map((booking) => {
            const resource = resources.find((candidate) => candidate.id === booking.resourceId);
            return (
              <CurrentBookingPanel
                key={booking.id}
                booking={booking}
                resource={resource}
                typeName={resource ? resolveTypeName(resource, resourceTypes, '') : ''}
                sshKeys={sshKeys}
                now={now}
                onViewInCalendar={handleViewInCalendar}
              />
            );
          })}
        </Stack>
      );
    }

    return (
      <Paper withBorder radius="md" className={classes.listPaper}>
        <ul className={classes.bookingList}>
          {groupBookings.map((booking) => (
            <BookingRow
              key={booking.id}
              booking={booking}
              isUpcoming={activeGroup === BOOKING_GROUPS.UPCOMING}
              now={now}
              onViewInCalendar={handleViewInCalendar}
            />
          ))}
        </ul>
      </Paper>
    );
  };

  return (
    <div className={classes.page}>
      <Group justify="space-between" align="center" mb="md">
        <Title order={1} size="h2">
          {t('myBookings.title')}
        </Title>
        <Button onClick={() => setIsBookingFormOpen(true)}>{t('myBookings.newBooking')}</Button>
      </Group>

      <Tabs value={activeGroup} onChange={(group) => group && setSelectedGroup(group)} mb="lg">
        <Tabs.List aria-label={t('myBookings.title')}>
          {GROUP_ORDER.map((group) => (
            <Tabs.Tab
              key={group}
              value={group}
              rightSection={
                <Text span size="sm" c="dimmed">
                  {bookingsByGroup[group].length}
                </Text>
              }
            >
              {t(GROUP_TEXT_KEYS[group].tab)}
            </Tabs.Tab>
          ))}
        </Tabs.List>
      </Tabs>

      {isLoading ? (
        <Center py="xl">
          <Loader />
        </Center>
      ) : (
        renderGroup()
      )}

      <BookingForm
        open={isBookingFormOpen}
        onClose={() => setIsBookingFormOpen(false)}
        onSave={handleSaveBooking}
        resources={resources}
      />
    </div>
  );
};

export default MyBookingsPage;
