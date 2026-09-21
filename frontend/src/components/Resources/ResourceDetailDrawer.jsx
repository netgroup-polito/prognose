import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import {
  Alert,
  Avatar,
  Badge,
  Box,
  Button,
  Center,
  Drawer,
  Group,
  Loader,
  NavLink,
  Paper,
  Stack,
  Tabs,
  Text,
  Title
} from '@mantine/core';
import {
  IconCalendarEvent,
  IconCalendarPlus,
  IconCategory,
  IconClock,
  IconExternalLink,
  IconFolder,
  IconMapPin,
  IconReceipt,
  IconServer
} from '@tabler/icons-react';
import { fetchEvents } from '../../services/bookingService';
import useApiError from '../../hooks/useApiError';
import { formatDate } from '../../utils/dateUtils';
import SpecLadder from './SpecLadder';
import AttachedDevices from './AttachedDevices';
import ResourceStatusBadge from './ResourceStatusBadge';
import { findChildResources } from '../../utils/resourceRelations';
import { parseSpecs } from '../../utils/specParser';
import { getSpecRowsForType, resolveTypeName } from '../../utils/resourceTypes';

const DRAWER_WIDTH_IN_PIXELS = 400;
const BOOKING_HISTORY_MONTHS = 3;
const SHOWN_PAST_BOOKINGS = 3;
const DRAWER_CLOSE_ANIMATION_MILLISECONDS = 300;

const TABS = {
  DETAILS: 'details',
  BOOKINGS: 'bookings',
  HIERARCHY: 'hierarchy'
};

const byUpcomingFirst = (now) => (first, second) => {
  const firstIsUpcoming = first.start > now;
  const secondIsUpcoming = second.start > now;
  if (firstIsUpcoming === secondIsUpcoming) return first.start - second.start;
  return firstIsUpcoming ? -1 : 1;
};

const describeInitials = (name) =>
  name
    ? name
        .split(' ')
        .map((part) => part[0])
        .join('')
    : 'U';

const InformationRow = ({ Icon, label, children }) => (
  <Group gap="xs" wrap="nowrap">
    <Icon size={18} color="var(--mantine-color-dimmed)" />
    <Text size="sm" c="dimmed" fw={500}>
      {label}
    </Text>
    <Group ml="auto">{children}</Group>
  </Group>
);

const ResourceDetailDrawer = ({
  open,
  resource,
  resourceTypes,
  allResources,
  getResourceTypeName,
  onClose,
  onResourceSelect
}) => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { withErrorHandling } = useApiError();
  const [activeTab, setActiveTab] = useState(TABS.DETAILS);
  const [bookings, setBookings] = useState([]);
  const [isLoadingBookings, setIsLoadingBookings] = useState(false);
  const [bookingsError, setBookingsError] = useState(null);

  const parentResource = useMemo(
    () => (resource?.parentId ? allResources.find((candidate) => candidate.id === resource.parentId) || null : null),
    [resource, allResources]
  );

  const childResources = useMemo(
    () => (resource ? findChildResources(resource, allResources) : []),
    [resource, allResources]
  );

  useEffect(() => {
    if (!resource) return;
    setActiveTab(TABS.DETAILS);
    setBookings([]);
    setBookingsError(null);
  }, [resource]);

  const loadResourceBookings = useCallback(async () => {
    setIsLoadingBookings(true);
    setBookingsError(null);
    try {
      await withErrorHandling(
        async () => {
          const startDate = new Date();
          startDate.setMonth(startDate.getMonth() - BOOKING_HISTORY_MONTHS);
          const endDate = new Date();
          endDate.setMonth(endDate.getMonth() + BOOKING_HISTORY_MONTHS);

          const eventsData = await fetchEvents({
            resourceId: resource.id,
            startDate: startDate.toISOString(),
            endDate: endDate.toISOString()
          });

          const now = new Date();
          setBookings(
            eventsData
              .map((event) => ({ ...event, start: new Date(event.start), end: new Date(event.end) }))
              .sort(byUpcomingFirst(now))
          );
        },
        { errorMessage: t('resourceExplorer.unableToLoadBookings'), showError: true, rethrowError: true }
      );
    } catch (error) {
      setBookingsError(error.message || t('resourceExplorer.errorLoadingBookings'));
    } finally {
      setIsLoadingBookings(false);
    }
  }, [resource, withErrorHandling, t]);

  useEffect(() => {
    if (resource && activeTab === TABS.BOOKINGS) loadResourceBookings();
  }, [resource, activeTab, loadResourceBookings]);

  const openRelatedResource = (resourceId) => {
    const relatedResource = allResources.find((candidate) => candidate.id === resourceId);
    if (!relatedResource || !onResourceSelect) return;
    onClose();
    setTimeout(() => onResourceSelect(relatedResource), DRAWER_CLOSE_ANIMATION_MILLISECONDS);
  };

  const openInCalendar = (booking) => {
    localStorage.setItem(
      'viewBookingInCalendar',
      JSON.stringify({
        date: (booking ? booking.start : new Date()).toISOString(),
        resourceId: resource.id,
        ...(booking && { id: booking.id })
      })
    );
    navigate('/calendar');
  };

  const renderDetailsTab = () => {
    const declaredType = resourceTypes.find((type) => type.id === resource.typeId);

    return (
      <Stack gap="lg">
        <Paper withBorder p="md">
          <Stack gap="md">
            <InformationRow Icon={IconCategory} label={t('resourceExplorer.type')}>
              <Badge color={declaredType?.color || 'gray'} autoContrast tt="none">
                {declaredType ? declaredType.name : t('resourceExplorer.unknownType')}
              </Badge>
            </InformationRow>

            <SpecLadder
              specs={parseSpecs(resource.specs)}
              rows={[
                'address',
                ...getSpecRowsForType(resolveTypeName(resource, resourceTypes, t('resourceExplorer.unknownType')))
              ]}
            />

            <InformationRow Icon={IconMapPin} label={t('resourceExplorer.location')}>
              <Text size="sm">{resource.location}</Text>
            </InformationRow>

            <InformationRow Icon={IconReceipt} label={t('resourceExplorer.status')}>
              <ResourceStatusBadge status={resource.status} />
            </InformationRow>
          </Stack>
        </Paper>

        {childResources.length > 0 && (
          <AttachedDevices
            resource={resource}
            allResources={allResources}
            resourceTypes={resourceTypes}
            onSelect={(device) => openRelatedResource(device.id)}
          />
        )}

        <div>
          <Text size="sm" fw={600} mb={4}>
            {t('resourceExplorer.resourceInformation')}
          </Text>
          <Text size="sm" c="dimmed">
            {t('resourceExplorer.resourceDescription')}
          </Text>
        </div>

        <Button
          variant="default"
          fullWidth
          leftSection={<IconCalendarEvent size={16} />}
          onClick={() => openInCalendar(null)}
        >
          {t('resourceExplorer.viewInCalendar')}
        </Button>
      </Stack>
    );
  };

  const renderBookingPeriod = (booking) => (
    <Group gap={6} mt={6} wrap="nowrap">
      <IconClock size={14} color="var(--mantine-color-dimmed)" />
      <Text size="sm" c="dimmed">
        {formatDate(booking.start, 'DD/MM/YYYY HH:mm')} - {formatDate(booking.end, 'HH:mm')}
      </Text>
    </Group>
  );

  const renderBookingsTab = () => {
    if (isLoadingBookings) {
      return (
        <Center py="xl">
          <Group gap="sm">
            <Loader size="sm" />
            <Text size="sm" c="dimmed">
              {t('resourceExplorer.loadingBookings')}
            </Text>
          </Group>
        </Center>
      );
    }
    if (bookingsError) {
      return <Alert color="red">{bookingsError}</Alert>;
    }

    const now = new Date();
    const upcomingBookings = bookings.filter((booking) => booking.start > now);
    const pastBookings = bookings.filter((booking) => booking.start <= now);

    return (
      <Stack gap="md">
        <Text size="sm" fw={600}>
          {t('resourceExplorer.upcomingBookings')}
        </Text>
        {upcomingBookings.length === 0 ? (
          <Alert color="blue" variant="light">
            {t('resourceExplorer.noUpcomingBookings')}
          </Alert>
        ) : (
          upcomingBookings.map((booking) => (
            <Paper key={booking.id} withBorder>
              <Box p="md">
                <Text size="sm" fw={600}>
                  {booking.title}
                </Text>
                {renderBookingPeriod(booking)}
                <Group gap="xs" mt={6}>
                  <Avatar size={24} radius="xl">
                    {describeInitials(booking.userName)}
                  </Avatar>
                  <Text size="sm" c="dimmed">
                    {booking.userName || t('resourceExplorer.unknownUser')}
                  </Text>
                </Group>
              </Box>
              <Button
                variant="light"
                fullWidth
                radius={0}
                rightSection={<IconExternalLink size={14} />}
                onClick={() => openInCalendar(booking)}
              >
                {t('resourceExplorer.viewDetails')}
              </Button>
            </Paper>
          ))
        )}

        {pastBookings.length > 0 && (
          <>
            <Text size="sm" fw={600}>
              {t('resourceExplorer.recentBookings')}
            </Text>
            {pastBookings.slice(0, SHOWN_PAST_BOOKINGS).map((booking) => (
              <Paper key={booking.id} withBorder p="md" opacity={0.8}>
                <Text size="sm" fw={600}>
                  {booking.title}
                </Text>
                {renderBookingPeriod(booking)}
                <Badge color="gray" variant="light" tt="none" mt="xs">
                  {t('resourceExplorer.completed')}
                </Badge>
              </Paper>
            ))}
            {pastBookings.length > SHOWN_PAST_BOOKINGS && (
              <Text size="sm" c="dimmed" ta="center">
                {t('resourceExplorer.andMorePastBookings', { count: pastBookings.length - SHOWN_PAST_BOOKINGS })}
              </Text>
            )}
          </>
        )}

        <Button
          variant="default"
          fullWidth
          leftSection={<IconCalendarPlus size={16} />}
          onClick={() => openInCalendar(null)}
        >
          {t('resourceExplorer.bookThisResource')}
        </Button>
      </Stack>
    );
  };

  const renderRelatedResource = (relatedResource, Icon) => (
    <NavLink
      key={relatedResource.id}
      component="button"
      label={relatedResource.name}
      description={getResourceTypeName(relatedResource.typeId)}
      leftSection={<Icon size={20} color="var(--mantine-primary-color-filled)" />}
      onClick={() => openRelatedResource(relatedResource.id)}
    />
  );

  const renderHierarchyTab = () => (
    <Stack gap="md">
      <Text size="sm" fw={600}>
        {t('resourceExplorer.resourceHierarchy')}
      </Text>

      {parentResource && (
        <div>
          <Text size="sm" c="dimmed" mb={4}>
            {t('resourceExplorer.parentResource')}
          </Text>
          <Paper withBorder p={4}>
            {renderRelatedResource(parentResource, IconFolder)}
          </Paper>
        </div>
      )}

      {childResources.length > 0 && (
        <div>
          <Text size="sm" c="dimmed" mb={4}>
            {t('resourceExplorer.childResources')}
          </Text>
          <Paper withBorder p={4}>
            {childResources.map((child) => renderRelatedResource(child, IconServer))}
          </Paper>
        </div>
      )}

      {!parentResource && childResources.length === 0 && (
        <Alert color="blue" variant="light">
          {t('resourceExplorer.noHierarchyRelationships')}
        </Alert>
      )}
    </Stack>
  );

  return (
    <Drawer
      opened={open}
      onClose={onClose}
      position="right"
      size={DRAWER_WIDTH_IN_PIXELS}
      title={resource && <Title order={2} size="h4">{resource.name}</Title>}
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      {resource && (
        <Tabs value={activeTab} onChange={(tab) => tab && setActiveTab(tab)} keepMounted={false}>
          <Tabs.List grow mb="md">
            <Tabs.Tab value={TABS.DETAILS}>{t('resourceExplorer.details')}</Tabs.Tab>
            <Tabs.Tab value={TABS.BOOKINGS}>{t('resourceExplorer.bookings')}</Tabs.Tab>
            <Tabs.Tab value={TABS.HIERARCHY}>{t('resourceExplorer.hierarchy')}</Tabs.Tab>
          </Tabs.List>
          <Tabs.Panel value={TABS.DETAILS}>{renderDetailsTab()}</Tabs.Panel>
          <Tabs.Panel value={TABS.BOOKINGS}>{renderBookingsTab()}</Tabs.Panel>
          <Tabs.Panel value={TABS.HIERARCHY}>{renderHierarchyTab()}</Tabs.Panel>
        </Tabs>
      )}
    </Drawer>
  );
};

export default ResourceDetailDrawer;
