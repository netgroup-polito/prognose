import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ActionIcon,
  Alert,
  Badge,
  Button,
  Center,
  Divider,
  Group,
  Loader,
  Modal,
  Paper,
  Pill,
  Select,
  SimpleGrid,
  Stack,
  Table,
  Text,
  TextInput,
  Title,
  Tooltip
} from '@mantine/core';
import {
  IconAlertCircle,
  IconAlertTriangle,
  IconDots,
  IconFilter,
  IconInfoCircle,
  IconNotes,
  IconRefresh,
  IconSearch,
  IconUser
} from '@tabler/icons-react';
import moment from 'moment';
import StatisticCard from '../Common/StatisticCard';
import TablePager from '../Common/TablePager';
import { formatDate } from '../../utils/dateUtils';
import useApiError from '../../hooks/useApiError';
import { fetchAuditLogById, fetchAuditLogs } from '../../services/auditLogService';
import classes from './Admin.module.css';

const ROWS_PER_PAGE_OPTIONS = [5, 10, 25, 50];
const DATE_TIME_INPUT_FORMAT = 'YYYY-MM-DDTHH:mm';
const ANY_VALUE = '';

const EMPTY_FILTERS = {
  entityType: '',
  entityId: '',
  logType: '',
  action: '',
  severity: '',
  startDate: null,
  endDate: null,
  searchQuery: ''
};

const TEXT_FILTER_LABEL_KEYS = {
  searchQuery: 'auditLogs.search',
  entityType: 'auditLogs.entityType',
  entityId: 'auditLogs.entityId',
  logType: 'auditLogs.type',
  action: 'auditLogs.action',
  severity: 'auditLogs.severity'
};

const LOG_TYPES = ['ADMIN', 'USER'];
const ACTIONS = ['CREATE', 'UPDATE', 'DELETE'];
const SEVERITIES = ['INFO', 'WARNING', 'ERROR'];
const ENTITY_TYPES = ['RESOURCE', 'RESOURCE-TYPE', 'EVENT', 'USER', 'NOTIFICATION', 'SITE', 'SITE-USER'];

const SEVERITY_APPEARANCE = {
  ERROR: { color: 'red', Icon: IconAlertCircle },
  WARNING: { color: 'yellow', Icon: IconAlertTriangle },
  INFO: { color: 'blue', Icon: IconInfoCircle }
};

const ACTION_COLORS = {
  CREATE: 'teal',
  UPDATE: 'blue',
  DELETE: 'red'
};

const toSentenceCase = (value) => (value ? value.charAt(0) + value.slice(1).toLowerCase() : value);

const SeverityBadge = ({ severity }) => {
  const { color, Icon } = SEVERITY_APPEARANCE[severity] || { color: 'gray', Icon: IconInfoCircle };
  return (
    <Badge variant="light" color={color} leftSection={<Icon size={12} />}>
      {toSentenceCase(severity)}
    </Badge>
  );
};

const LogTypeBadge = ({ logType }) => (
  <Badge variant="light" color={logType === 'ADMIN' ? 'rack' : 'grape'}>
    {toSentenceCase(logType)}
  </Badge>
);

const ActionBadge = ({ action }) => (
  <Badge variant="light" color={ACTION_COLORS[action] || 'gray'}>
    {toSentenceCase(action)}
  </Badge>
);

const DetailField = ({ label, children }) => (
  <div>
    <Text size="sm" c="dimmed" fw={500}>
      {label}
    </Text>
    <div>{children}</div>
  </div>
);

const LogDetailsDialog = ({ log, onClose }) => {
  const { t } = useTranslation();

  return (
    <Modal
      opened={Boolean(log)}
      onClose={onClose}
      size="xl"
      title={t('auditLogs.logDetails')}
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      {log && (
        <Stack gap="md">
          <SimpleGrid cols={{ base: 1, md: 2 }}>
            <DetailField label={t('auditLogs.id')}>{log.id}</DetailField>
            <DetailField label={t('auditLogs.timestamp')}>{formatDate(log.timestamp, 'DD/MM/YYYY HH:mm:ss')}</DetailField>
            <DetailField label={t('auditLogs.site')}>{log.siteName || t('auditLogs.notApplicable')}</DetailField>
            {log.username && <DetailField label={t('auditLogs.username')}>{log.username}</DetailField>}
          </SimpleGrid>
          <SimpleGrid cols={{ base: 1, md: 3 }}>
            <DetailField label={t('auditLogs.type')}>
              <LogTypeBadge logType={log.logType} />
            </DetailField>
            <DetailField label={t('auditLogs.action')}>
              <ActionBadge action={log.action} />
            </DetailField>
            <DetailField label={t('auditLogs.severity')}>
              <SeverityBadge severity={log.severity} />
            </DetailField>
          </SimpleGrid>
          <SimpleGrid cols={{ base: 1, md: 2 }}>
            <DetailField label={t('auditLogs.entityType')}>{log.entityType}</DetailField>
            <DetailField label={t('auditLogs.entityId')}>{log.entityId}</DetailField>
          </SimpleGrid>
          <Divider />
          <DetailField label={t('auditLogs.details')}>
            <Paper withBorder p="sm" mt={4}>
              <Text>{log.details}</Text>
            </Paper>
          </DetailField>
          <Group justify="flex-end">
            <Button variant="default" onClick={onClose}>
              {t('common.close')}
            </Button>
          </Group>
        </Stack>
      )}
    </Modal>
  );
};

const toDateInputValue = (date) => (date ? moment(date).format(DATE_TIME_INPUT_FORMAT) : '');

const AuditLogsManagement = () => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const [logs, setLogs] = useState([]);
  const [selectedLog, setSelectedLog] = useState(null);
  const [isLoading, setIsLoading] = useState(false);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(10);
  const [counts, setCounts] = useState({ total: 0, admin: 0, user: 0, error: 0 });
  const [filters, setFilters] = useState(EMPTY_FILTERS);
  const [areAdvancedFiltersVisible, setAreAdvancedFiltersVisible] = useState(false);
  const [errorMessage, setErrorMessage] = useState('');

  const loadAuditLogs = useCallback(async () => {
    setIsLoading(true);
    setErrorMessage('');
    try {
      await withErrorHandling(
        async () => {
          const textFilters = Object.fromEntries(
            Object.keys(TEXT_FILTER_LABEL_KEYS)
              .filter((key) => filters[key])
              .map((key) => [key, filters[key]])
          );
          const result = await fetchAuditLogs({
            ...textFilters,
            ...(filters.startDate && { startDate: filters.startDate.toISOString() }),
            ...(filters.endDate && { endDate: filters.endDate.toISOString() }),
            page,
            size: rowsPerPage
          });
          const data = result && result.success ? result.data : null;
          setLogs(data?.logs || []);
          setCounts({
            total: data?.totalElements || 0,
            admin: data?.adminLogsCount || 0,
            user: data?.userLogsCount || 0,
            error: data?.errorLogsCount || 0
          });
        },
        { errorMessage: t('auditLogs.errorLoadingLogs'), showError: true, rethrowError: true }
      );
    } catch (error) {
      setErrorMessage(t('auditLogs.errorLoadingLogs'));
    } finally {
      setIsLoading(false);
    }
  }, [withErrorHandling, t, filters, page, rowsPerPage]);

  useEffect(() => {
    loadAuditLogs();
  }, [loadAuditLogs]);

  const openLog = async (logId) => {
    await withErrorHandling(
      async () => {
        setSelectedLog(await fetchAuditLogById(logId));
      },
      { errorMessage: t('auditLogs.errorLoadingLogDetails'), showError: true }
    );
  };

  const changeFilters = (changes) => {
    setFilters((previous) => ({ ...previous, ...changes }));
    setPage(0);
  };

  const resetFilters = () => changeFilters(EMPTY_FILTERS);

  const hasActiveFilters = Object.values(filters).some((value) => value !== '' && value !== null);

  const activeFilterPills = [
    ...Object.entries(TEXT_FILTER_LABEL_KEYS)
      .filter(([key]) => filters[key])
      .map(([key, labelKey]) => ({
        key,
        label: `${t(labelKey)}: ${filters[key]}`,
        clear: { [key]: '' }
      })),
    ...(filters.startDate && filters.endDate
      ? [
          {
            key: 'dateRange',
            label: `${t('auditLogs.dateRange')}: ${formatDate(filters.startDate)} - ${formatDate(filters.endDate)}`,
            clear: { startDate: null, endDate: null }
          }
        ]
      : [])
  ];

  const buildOptions = (allLabelKey, values) => [
    { value: ANY_VALUE, label: t(allLabelKey) },
    ...values.map((value) => ({ value, label: value }))
  ];

  const renderSelectFilter = (name, labelKey, allLabelKey, values) => (
    <Select
      label={t(labelKey)}
      allowDeselect={false}
      data={buildOptions(allLabelKey, values)}
      value={filters[name]}
      onChange={(value) => changeFilters({ [name]: value ?? ANY_VALUE })}
    />
  );

  const renderDateFilter = (name, labelKey) => (
    <TextInput
      type="datetime-local"
      label={t(labelKey)}
      value={toDateInputValue(filters[name])}
      onChange={(changeEvent) => {
        const { value } = changeEvent.currentTarget;
        changeFilters({ [name]: value ? moment(value) : null });
      }}
    />
  );

  const renderRows = () => {
    if (isLoading) {
      return (
        <Table.Tr>
          <Table.Td colSpan={9}>
            <Center py="md">
              <Loader />
            </Center>
          </Table.Td>
        </Table.Tr>
      );
    }
    if (logs.length === 0) {
      return (
        <Table.Tr>
          <Table.Td colSpan={9}>
            <Text c="dimmed" ta="center" py="md">
              {t('auditLogs.noLogsFound')}
            </Text>
          </Table.Td>
        </Table.Tr>
      );
    }
    return logs.map((log) => {
      const summary = log.details || log.shortDetails;
      return (
        <Table.Tr key={log.id}>
          <Table.Td className={classes.noWrapCell}>{log.id}</Table.Td>
          <Table.Td className={classes.noWrapCell}>{formatDate(log.timestamp, 'DD/MM/YYYY HH:mm')}</Table.Td>
          <Table.Td className={classes.noWrapCell}>{log.siteName || '-'}</Table.Td>
          <Table.Td className={classes.noWrapCell}>
            <LogTypeBadge logType={log.logType} />
          </Table.Td>
          <Table.Td className={classes.noWrapCell}>{log.entityType}</Table.Td>
          <Table.Td>
            <ActionBadge action={log.action} />
          </Table.Td>
          <Table.Td>
            <SeverityBadge severity={log.severity} />
          </Table.Td>
          <Table.Td className={classes.detailsCell}>
            <Text size="sm">{summary}</Text>
          </Table.Td>
          <Table.Td ta="right">
            <Tooltip label={t('auditLogs.viewDetails')}>
              <ActionIcon variant="subtle" color="gray" aria-label={t('auditLogs.viewDetails')} onClick={() => openLog(log.id)}>
                <IconDots size={18} />
              </ActionIcon>
            </Tooltip>
          </Table.Td>
        </Table.Tr>
      );
    });
  };

  return (
    <div>
      <Title order={2} size="h3" mb="lg">
        {t('auditLogs.title')}
      </Title>

      <SimpleGrid cols={{ base: 1, sm: 2, lg: 4 }} mb="lg">
        <StatisticCard label={t('auditLogs.totalLogs')} value={counts.total} Icon={IconNotes} color="rack" />
        <StatisticCard label={t('auditLogs.adminLogs')} value={counts.admin} Icon={IconUser} color="grape" />
        <StatisticCard label={t('auditLogs.userLogs')} value={counts.user} Icon={IconUser} color="blue" />
        <StatisticCard label={t('auditLogs.errorLogs')} value={counts.error} Icon={IconAlertCircle} color="red" />
      </SimpleGrid>

      <Paper withBorder p="md" mb="lg">
        <Stack gap="sm">
          <Group gap="sm" wrap="wrap">
            <TextInput
              className={classes.grow}
              placeholder={t('auditLogs.search')}
              aria-label={t('auditLogs.search')}
              leftSection={<IconSearch size={16} />}
              value={filters.searchQuery}
              onChange={(changeEvent) => changeFilters({ searchQuery: changeEvent.currentTarget.value })}
            />
            <Button
              variant="default"
              leftSection={<IconFilter size={16} />}
              onClick={() => setAreAdvancedFiltersVisible(!areAdvancedFiltersVisible)}
            >
              {areAdvancedFiltersVisible ? t('auditLogs.hideFilters') : t('auditLogs.showFilters')}
            </Button>
            <Button variant="default" leftSection={<IconRefresh size={16} />} onClick={loadAuditLogs}>
              {t('auditLogs.refresh')}
            </Button>
            {hasActiveFilters && (
              <Button variant="subtle" color="red" onClick={resetFilters}>
                {t('auditLogs.resetFilters')}
              </Button>
            )}
          </Group>

          {activeFilterPills.length > 0 && (
            <Pill.Group>
              {activeFilterPills.map((filter) => (
                <Pill key={filter.key} withRemoveButton onRemove={() => changeFilters(filter.clear)}>
                  {filter.label}
                </Pill>
              ))}
            </Pill.Group>
          )}

          {areAdvancedFiltersVisible && (
            <Stack gap="sm">
              <SimpleGrid cols={{ base: 1, md: 3 }}>
                {renderSelectFilter('logType', 'auditLogs.type', 'auditLogs.allTypes', LOG_TYPES)}
                {renderSelectFilter('action', 'auditLogs.action', 'auditLogs.allActions', ACTIONS)}
                {renderSelectFilter('severity', 'auditLogs.severity', 'auditLogs.allSeverities', SEVERITIES)}
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, md: 2 }}>
                {renderSelectFilter('entityType', 'auditLogs.entityType', 'auditLogs.allEntityTypes', ENTITY_TYPES)}
                <TextInput
                  label={t('auditLogs.entityId')}
                  placeholder={t('auditLogs.filterByEntityId')}
                  value={filters.entityId}
                  onChange={(changeEvent) => changeFilters({ entityId: changeEvent.currentTarget.value })}
                />
              </SimpleGrid>
              <SimpleGrid cols={{ base: 1, md: 2 }}>
                {renderDateFilter('startDate', 'auditLogs.startDate')}
                {renderDateFilter('endDate', 'auditLogs.endDate')}
              </SimpleGrid>
            </Stack>
          )}
        </Stack>
      </Paper>

      {errorMessage && (
        <Alert color="red" mb="lg">
          {errorMessage}
        </Alert>
      )}

      <Paper withBorder>
        <Table.ScrollContainer minWidth={900}>
          <Table highlightOnHover>
            <Table.Thead>
              <Table.Tr>
                <Table.Th className={classes.noWrapCell}>{t('auditLogs.id')}</Table.Th>
                <Table.Th className={classes.noWrapCell}>{t('auditLogs.timestamp')}</Table.Th>
                <Table.Th className={classes.noWrapCell}>{t('auditLogs.site')}</Table.Th>
                <Table.Th className={classes.noWrapCell}>{t('auditLogs.type')}</Table.Th>
                <Table.Th className={classes.noWrapCell}>{t('auditLogs.entityType')}</Table.Th>
                <Table.Th className={classes.noWrapCell}>{t('auditLogs.action')}</Table.Th>
                <Table.Th className={classes.noWrapCell}>{t('auditLogs.severity')}</Table.Th>
                <Table.Th>{t('auditLogs.details')}</Table.Th>
                <Table.Th ta="right">{t('auditLogs.actions')}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>{renderRows()}</Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Paper>

      <TablePager
        totalRows={counts.total}
        page={page}
        rowsPerPage={rowsPerPage}
        rowsPerPageOptions={ROWS_PER_PAGE_OPTIONS}
        onPageChange={setPage}
        onRowsPerPageChange={(size) => {
          setRowsPerPage(size);
          setPage(0);
        }}
      />

      <LogDetailsDialog log={selectedLog} onClose={() => setSelectedLog(null)} />
    </div>
  );
};

export default AuditLogsManagement;
