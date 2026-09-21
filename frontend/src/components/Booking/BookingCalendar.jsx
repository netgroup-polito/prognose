import React, { useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import moment from 'moment';
import 'moment/locale/it';
import 'moment/locale/en-gb';
import { ActionIcon, Button, Center, Group, Loader, Paper, SegmentedControl, Tabs, Text, Title, Tooltip } from '@mantine/core';
import { IconChevronLeft, IconChevronRight, IconPlus } from '@tabler/icons-react';
import BookingForm from './BookingForm';
import StatusToast from '../Common/StatusToast';
import classes from './BookingCalendar.module.css';
import ResourceTimeline from './Timeline/ResourceTimeline';
import ResourceSearchField from './Timeline/ResourceSearchField';
import {
  TIMELINE_SPAN_DAY,
  TIMELINE_SPAN_MONTH,
  TIMELINE_SPAN_WEEK,
  createTimelineWindow
} from './Timeline/timelineLayout';
import { createEvent, deleteEvent, fetchEvents, updateEvent } from '../../services/bookingService';
import { fetchResources } from '../../services/resourceService';
import { fetchResourceTypes } from '../../services/resourceTypeService';
import { AuthContext } from '../../context/AuthContext';
import { SiteContext } from '../../context/SiteContext';
import useApiError from '../../hooks/useApiError';
import { formatTimelineWindowLabel } from '../../utils/bookingTime';
import { filterResourcesByName } from '../../utils/resourceSearch';
import { DECLARED_TYPE_ORDER } from '../../utils/resourceTypes';

const ALL_DEVICE_TYPES = 'all';
const NEW_BOOKING_LEAD_MILLISECONDS = 5 * 60 * 1000;
const NEW_BOOKING_LENGTH_MILLISECONDS = 60 * 60 * 1000;

const SPAN_OPTIONS = [
  {
    span: TIMELINE_SPAN_DAY,
    labelKey: 'bookingCalendar.day',
    previousKey: 'bookingCalendar.previousDay',
    nextKey: 'bookingCalendar.nextDay'
  },
  {
    span: TIMELINE_SPAN_WEEK,
    labelKey: 'bookingCalendar.week',
    previousKey: 'bookingCalendar.previousWeek',
    nextKey: 'bookingCalendar.nextWeek'
  },
  {
    span: TIMELINE_SPAN_MONTH,
    labelKey: 'bookingCalendar.month',
    previousKey: 'bookingCalendar.previousMonth',
    nextKey: 'bookingCalendar.nextMonth'
  }
];

const generateMonthKey = (date) => {
  const day = date instanceof Date ? date : new Date(date);
  return `${day.getFullYear()}-${day.getMonth() + 1}`;
};

const toBookingWithDates = (booking) => ({
  ...booking,
  start: new Date(booking.start),
  end: new Date(booking.end)
});

const BookingCalendar = () => {
  const { t, i18n } = useTranslation();
  const { currentUser } = useContext(AuthContext);
  const { currentSite } = useContext(SiteContext);
  const { withErrorHandling } = useApiError();
  const [timelineSpan, setTimelineSpan] = useState(TIMELINE_SPAN_WEEK);
  const [selectedDate, setSelectedDate] = useState(new Date());
  const [searchText, setSearchText] = useState('');
  const [resourceIdToReveal, setResourceIdToReveal] = useState(null);
  const [selectedTypeName, setSelectedTypeName] = useState(null);
  const [events, setEvents] = useState([]);
  const [resources, setResources] = useState([]);
  const [resourceTypes, setResourceTypes] = useState([]);
  const [isBookingModalOpen, setIsBookingModalOpen] = useState(false);
  const [selectedEvent, setSelectedEvent] = useState(null);
  const [isLoading, setIsLoading] = useState(true);
  const [bookingToHighlight, setBookingToHighlight] = useState(null);
  const [bookingIdToOpen, setBookingIdToOpen] = useState(null);
  const [notification, setNotification] = useState(null);
  const [loadedMonths, setLoadedMonths] = useState(new Set());
  const [loadingMonths, setLoadingMonths] = useState(new Set());

  useEffect(() => {
    moment.locale((i18n.language || 'it').startsWith('en') ? 'en-gb' : 'it');
  }, [i18n.language]);

  useEffect(() => {
    setLoadedMonths(new Set());
    setEvents([]);
    setResources([]);
    setSearchText('');
    setSelectedTypeName(null);
  }, [currentSite]);

  useEffect(() => {
    const loadResourcesAndTypes = async () => {
      await withErrorHandling(async () => {
        const siteFilter = currentSite?.id ? { siteId: currentSite.id } : {};
        const [resourcesData, typesData] = await Promise.all([
          fetchResources(siteFilter),
          fetchResourceTypes(siteFilter)
        ]);
        setResources(Array.isArray(resourcesData) ? resourcesData : []);
        setResourceTypes(Array.isArray(typesData) ? typesData : []);
      }, { errorMessage: t('errors.unableToLoadCalendarData'), showError: true });
    };

    loadResourcesAndTypes();
  }, [currentSite, withErrorHandling, t]);

  useEffect(() => {
    const storedBooking = localStorage.getItem('viewBookingInCalendar');
    if (!storedBooking) return;
    localStorage.removeItem('viewBookingInCalendar');
    try {
      const booking = JSON.parse(storedBooking);
      if (booking.date) {
        setSelectedDate(new Date(booking.date));
        setTimelineSpan(TIMELINE_SPAN_DAY);
      }
      if (booking.id) {
        setBookingToHighlight(booking.id);
        setBookingIdToOpen(booking.id);
      }
      if (booking.resourceId) setResourceIdToReveal(booking.resourceId);
    } catch (error) {
      console.error('Error parsing booking data:', error);
    }
  }, []);

  const showNotification = (message, severity = 'success') => setNotification({ message, severity });

  const loadEventsForDateRange = useCallback(async (startDate, endDate, monthKeys) => {
    if (monthKeys.some(key => loadingMonths.has(key))) return;
    setLoadingMonths(previous => new Set([...previous, ...monthKeys]));
    setIsLoading(true);
    try {
      await withErrorHandling(async () => {
        const eventsData = await fetchEvents({
          ...(currentSite?.id ? { siteId: currentSite.id } : {}),
          startDate: startDate.toISOString(),
          endDate: endDate.toISOString()
        });

        const loadedEvents = eventsData.map(event => ({
          ...toBookingWithDates(event),
          resourceName: event.resourceName || t('bookingForm.unknownResource')
        }));

        setEvents(previousEvents => {
          const eventsById = new Map(previousEvents.map(event => [event.id, event]));
          loadedEvents.forEach(event => eventsById.set(event.id, event));
          return Array.from(eventsById.values());
        });
        setLoadedMonths(previous => new Set([...previous, ...monthKeys]));
      }, {
        errorMessage: t('errors.unableToLoadCalendarData'),
        showError: true
      });
    } finally {
      setIsLoading(false);
      setLoadingMonths(previous => {
        const stillLoading = new Set(previous);
        monthKeys.forEach(key => stillLoading.delete(key));
        return stillLoading;
      });
    }
  }, [withErrorHandling, t, currentSite, loadingMonths]);

  useEffect(() => {
    if (!bookingIdToOpen) return;
    const bookingToOpen = events.find(event => event.id === bookingIdToOpen);
    if (!bookingToOpen) return;
    setSelectedEvent(bookingToOpen);
    setIsBookingModalOpen(true);
    setBookingIdToOpen(null);
  }, [bookingIdToOpen, events]);

  useEffect(() => {
    const currentMonthStart = moment(selectedDate).startOf('month');
    const previousMonthStart = moment(currentMonthStart).subtract(1, 'month');
    const nextMonthStart = moment(currentMonthStart).add(1, 'month');
    const monthKeys = [previousMonthStart, currentMonthStart, nextMonthStart].map(generateMonthKey);

    if (!monthKeys.every(key => loadedMonths.has(key) || loadingMonths.has(key))) {
      loadEventsForDateRange(
        previousMonthStart.toDate(),
        moment(nextMonthStart).endOf('month').toDate(),
        monthKeys
      );
    }
  }, [selectedDate, loadedMonths, loadingMonths, loadEventsForDateRange]);

  const resolveTypeName = useCallback((resource) => {
    const declaredType = resourceTypes.find(type => type.id === resource.typeId);
    return resource.typeName || (declaredType && declaredType.name) || t('timeline.otherType');
  }, [resourceTypes, t]);

  useEffect(() => {
    if (!resourceIdToReveal || resources.length === 0) return;
    const resource = resources.find(candidate => candidate.id === resourceIdToReveal);
    if (resource) {
      setSelectedTypeName(resolveTypeName(resource));
      setSearchText(resource.name);
    }
    setResourceIdToReveal(null);
  }, [resourceIdToReveal, resources, resolveTypeName]);

  const availableTypeNames = useMemo(() => {
    const rankOf = (name) => {
      const index = DECLARED_TYPE_ORDER.indexOf(name);
      return index === -1 ? DECLARED_TYPE_ORDER.length : index;
    };
    return [...new Set(resources.map(resolveTypeName))].sort(
      (first, second) => rankOf(first) - rankOf(second) || first.localeCompare(second)
    );
  }, [resources, resolveTypeName]);

  const activeTypeName = selectedTypeName || availableTypeNames[0] || ALL_DEVICE_TYPES;

  const resourcesOfActiveType = useMemo(
    () => activeTypeName === ALL_DEVICE_TYPES
      ? resources
      : resources.filter(resource => resolveTypeName(resource) === activeTypeName),
    [resources, activeTypeName, resolveTypeName]
  );

  const timelineResources = useMemo(
    () => filterResourcesByName(resourcesOfActiveType, searchText),
    [resourcesOfActiveType, searchText]
  );

  const timelineWindow = useMemo(
    () => createTimelineWindow(timelineSpan, selectedDate),
    [timelineSpan, selectedDate]
  );

  const activeSpanOption = SPAN_OPTIONS.find(option => option.span === timelineSpan);

  const openNewBooking = (resourceId, start, end) => {
    setSelectedEvent({
      title: '',
      resourceId,
      start,
      end,
      description: '',
      userId: currentUser?.id
    });
    setIsBookingModalOpen(true);
  };

  const handleNewBooking = () => {
    const start = new Date(Date.now() + NEW_BOOKING_LEAD_MILLISECONDS);
    openNewBooking('', start, new Date(start.getTime() + NEW_BOOKING_LENGTH_MILLISECONDS));
  };

  const handleSelectSlot = (slotInfo) => {
    const earliestStart = new Date(Date.now() + NEW_BOOKING_LEAD_MILLISECONDS);
    const start = slotInfo.start > earliestStart ? slotInfo.start : earliestStart;
    const end = slotInfo.end > start ? slotInfo.end : new Date(start.getTime() + NEW_BOOKING_LENGTH_MILLISECONDS);
    openNewBooking(slotInfo.resourceId ?? '', start, end);
  };

  const handleSelectEvent = (event) => {
    setSelectedEvent(event);
    setIsBookingModalOpen(true);
  };

  const handleSaveBooking = async (bookingData) => {
    const isUpdate = Boolean(bookingData.id);
    const bookingWithDates = toBookingWithDates(bookingData);

    const result = await withErrorHandling(async () => {
      const savedBooking = isUpdate
        ? await updateEvent(bookingWithDates.id, bookingWithDates)
        : await createEvent(bookingWithDates);
      return toBookingWithDates(savedBooking);
    }, {
      errorMessage: isUpdate
        ? t('bookingCalendar.unableToUpdateBooking')
        : t('bookingCalendar.unableToCreateBooking'),
      showError: true
    });

    if (!result || result.status) return false;

    const resourceName = resources.find(resource => resource.id === result.resourceId)?.name
      || t('bookingForm.unknownResource');
    const savedBooking = { ...result, resourceName };

    if (isUpdate) {
      setEvents(events.map(event => event.id === savedBooking.id ? savedBooking : event));
      showNotification(t('bookingCalendar.bookingUpdatedSuccess', { title: savedBooking.title }));
    } else {
      setEvents([...events, savedBooking]);
      showNotification(t('bookingCalendar.bookingCreatedSuccess', { title: savedBooking.title }));
    }
    setIsBookingModalOpen(false);
    setSelectedEvent(null);
    return true;
  };

  const handleDeleteBooking = async (eventId) => {
    const eventToDelete = events.find(event => event.id === eventId);
    const eventTitle = eventToDelete ? eventToDelete.title : t('bookingCalendar.selected');

    const success = await withErrorHandling(async () => {
      await deleteEvent(eventId);
      return true;
    }, {
      errorMessage: t('bookingCalendar.unableToDeleteBooking'),
      showError: true
    });

    if (success) {
      setEvents(events.filter(event => event.id !== eventId));
      setIsBookingModalOpen(false);
      setSelectedEvent(null);
      showNotification(t('bookingCalendar.bookingDeletedSuccess', { title: eventTitle }), 'info');
    }
  };

  const handlePrevious = () => setSelectedDate(moment(selectedDate).subtract(1, timelineSpan).toDate());
  const handleNext = () => setSelectedDate(moment(selectedDate).add(1, timelineSpan).toDate());
  const handleToday = () => setSelectedDate(new Date());

  const renderNoMatchingResources = () => (
    <div className={classes.noMatches}>
      <Text>{t('bookingCalendar.noMatchingResources', { searchText: searchText.trim() })}</Text>
      <Text size="sm" c="dimmed">
        {t('bookingCalendar.noMatchingResourcesHint')}
      </Text>
      <Group gap="xs" mt="xs">
        {activeTypeName !== ALL_DEVICE_TYPES && (
          <Button variant="subtle" onClick={() => setSelectedTypeName(ALL_DEVICE_TYPES)}>
            {t('bookingCalendar.searchAllTypes')}
          </Button>
        )}
        <Button variant="subtle" onClick={() => setSearchText('')}>
          {t('bookingCalendar.clearSearch')}
        </Button>
      </Group>
    </div>
  );

  const renderTimeline = () => {
    if (isLoading) {
      return (
        <Center py={64}>
          <Loader />
        </Center>
      );
    }
    if (searchText.trim() && timelineResources.length === 0) {
      return renderNoMatchingResources();
    }
    return (
      <ResourceTimeline
        resources={timelineResources}
        allResources={resources}
        events={events}
        resourceTypes={resourceTypes}
        timelineWindow={timelineWindow}
        currentUserId={currentUser?.id}
        highlightedBookingId={bookingToHighlight}
        declaredTypeOrder={DECLARED_TYPE_ORDER}
        showGroupHeadings={activeTypeName === ALL_DEVICE_TYPES}
        onSelectBooking={handleSelectEvent}
        onSelectEmptySlot={handleSelectSlot}
      />
    );
  };

  return (
    <div className={classes.page}>
      <Paper withBorder p="md">
        <div className={classes.toolbar}>
          <SegmentedControl
            value={timelineSpan}
            onChange={setTimelineSpan}
            aria-label={t('bookingCalendar.periodShown')}
            data={SPAN_OPTIONS.map((option) => ({ value: option.span, label: t(option.labelKey) }))}
          />

          <div className={classes.navigation}>
            <Tooltip label={moment().format('dddd D MMMM')}>
              <Button variant="default" onClick={handleToday} mr="xs">
                {t('bookingCalendar.today')}
              </Button>
            </Tooltip>
            <Tooltip label={t(activeSpanOption.previousKey)}>
              <ActionIcon
                variant="subtle"
                color="gray"
                size="lg"
                onClick={handlePrevious}
                aria-label={t(activeSpanOption.previousKey)}
              >
                <IconChevronLeft size={22} />
              </ActionIcon>
            </Tooltip>
            <Tooltip label={t(activeSpanOption.nextKey)}>
              <ActionIcon
                variant="subtle"
                color="gray"
                size="lg"
                onClick={handleNext}
                aria-label={t(activeSpanOption.nextKey)}
              >
                <IconChevronRight size={22} />
              </ActionIcon>
            </Tooltip>
            <Title order={1} size="h4" aria-live="polite" className={classes.windowLabel}>
              {formatTimelineWindowLabel(timelineWindow)}
            </Title>
          </div>

          <div className={classes.actions}>
            <ResourceSearchField
              resources={resourcesOfActiveType}
              searchText={searchText}
              onSearchTextChange={setSearchText}
              className={classes.search}
            />
            <Button leftSection={<IconPlus size={18} />} onClick={handleNewBooking} className={classes.newBooking}>
              {t('bookingCalendar.newBooking')}
            </Button>
          </div>
        </div>

        {availableTypeNames.length > 1 && (
          <Tabs value={activeTypeName} onChange={(typeName) => typeName && setSelectedTypeName(typeName)} className={classes.typeTabs}>
            <Tabs.List aria-label={t('timeline.deviceType')}>
              {availableTypeNames.map((typeName) => (
                <Tabs.Tab key={typeName} value={typeName}>
                  {typeName}
                </Tabs.Tab>
              ))}
              <Tabs.Tab value={ALL_DEVICE_TYPES}>{t('timeline.allTypes')}</Tabs.Tab>
            </Tabs.List>
          </Tabs>
        )}

        {renderTimeline()}
      </Paper>

      <BookingForm
        open={isBookingModalOpen}
        onClose={() => {
          setIsBookingModalOpen(false);
          setSelectedEvent(null);
        }}
        booking={selectedEvent}
        onSave={handleSaveBooking}
        onDelete={handleDeleteBooking}
        resources={resources}
        bookings={events}
      />

      <StatusToast
        message={notification?.message}
        severity={notification?.severity}
        onClose={() => setNotification(null)}
      />
    </div>
  );
};

export default BookingCalendar;
