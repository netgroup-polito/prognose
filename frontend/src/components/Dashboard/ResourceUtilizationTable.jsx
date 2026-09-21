import React, { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { Group, Paper, Progress, Table, Text } from '@mantine/core';
import ResourceStatusBadge from '../Resources/ResourceStatusBadge';

const MILLISECONDS_PER_HOUR = 60 * 60 * 1000;
const HOURS_IN_A_MONTH = 24 * 30;
const LOW_UTILIZATION_PERCENT = 30;
const HIGH_UTILIZATION_PERCENT = 70;

const describeUtilizationColor = (rate) => {
  if (rate < LOW_UTILIZATION_PERCENT) return 'teal';
  if (rate < HIGH_UTILIZATION_PERCENT) return 'rack';
  return 'red';
};

const ResourceUtilizationTable = ({ resources, events, resourceTypes }) => {
  const { t } = useTranslation();

  const rows = useMemo(() => {
    if (!resources || !events) return [];
    return resources.map((resource) => {
      const resourceType = resourceTypes.find((type) => type.id === resource.typeId);
      const resourceEvents = events.filter((event) => event.resourceId === resource.id);
      const bookedHours = resourceEvents.reduce(
        (total, event) => total + (new Date(event.end) - new Date(event.start)) / MILLISECONDS_PER_HOUR,
        0
      );
      return {
        id: resource.id,
        name: resource.name,
        typeName: resourceType ? resourceType.name : t('upcomingReservations.na'),
        status: resource.status,
        bookingCount: resourceEvents.length,
        utilizationRate: Math.min(100, Math.round((bookedHours / HOURS_IN_A_MONTH) * 100))
      };
    });
  }, [resources, events, resourceTypes, t]);

  if (rows.length === 0) {
    return (
      <Text c="dimmed" ta="center" p="lg">
        {t('utilization.noData')}
      </Text>
    );
  }

  return (
    <Paper withBorder>
      <Table.ScrollContainer minWidth={650}>
        <Table highlightOnHover>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>{t('utilization.resourceName')}</Table.Th>
              <Table.Th>{t('utilization.type')}</Table.Th>
              <Table.Th>{t('utilization.status')}</Table.Th>
              <Table.Th>{t('utilization.bookings')}</Table.Th>
              <Table.Th>{t('utilization.monthlyUtilizationRate')}</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {rows.map((row) => (
              <Table.Tr key={row.id}>
                <Table.Td>{row.name}</Table.Td>
                <Table.Td>{row.typeName}</Table.Td>
                <Table.Td>
                  <ResourceStatusBadge status={row.status} />
                </Table.Td>
                <Table.Td>{row.bookingCount}</Table.Td>
                <Table.Td>
                  <Group gap="sm" wrap="nowrap">
                    <Progress
                      flex={1}
                      size="md"
                      value={row.utilizationRate}
                      color={describeUtilizationColor(row.utilizationRate)}
                      aria-label={t('utilization.monthlyUtilizationRate')}
                    />
                    <Text size="sm" c="dimmed" w={40}>
                      {row.utilizationRate}%
                    </Text>
                  </Group>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Paper>
  );
};

export default ResourceUtilizationTable;
