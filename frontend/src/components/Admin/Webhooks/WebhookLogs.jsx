import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ActionIcon,
  Badge,
  Button,
  Center,
  Group,
  Loader,
  Modal,
  Paper,
  Select,
  Stack,
  Table,
  Text,
  Tooltip
} from '@mantine/core';
import { IconEye, IconRefresh } from '@tabler/icons-react';
import StatusPill from '../../Common/StatusPill';
import TablePager from '../../Common/TablePager';
import { fetchWebhookLogs } from '../../../services/webhookService';
import { getEventTypeName } from '../../../models/webhook';
import useApiError from '../../../hooks/useApiError';
import { formatDate } from '../../../utils/dateUtils';
import classes from '../Admin.module.css';

const ROWS_PER_PAGE_OPTIONS = [5, 10, 20, 50];
const DATE_TIME_FORMAT = 'DD/MM/YYYY HH:mm:ss';
const ANY_VALUE = '';

const formatPayload = (payload) => {
  if (!payload) return '';
  try {
    return JSON.stringify(JSON.parse(payload), null, 2);
  } catch (error) {
    return payload;
  }
};

const DetailRow = ({ label, children }) => (
  <Group justify="space-between" wrap="nowrap">
    <Text size="sm" c="dimmed" fw={500}>
      {label}
    </Text>
    {children}
  </Group>
);

const WebhookLogs = ({ webhooks }) => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const [logs, setLogs] = useState([]);
  const [isLoading, setIsLoading] = useState(true);
  const [selectedLog, setSelectedLog] = useState(null);
  const [page, setPage] = useState(0);
  const [rowsPerPage, setRowsPerPage] = useState(10);
  const [webhookFilter, setWebhookFilter] = useState(ANY_VALUE);
  const [successFilter, setSuccessFilter] = useState(ANY_VALUE);
  const [totalLogs, setTotalLogs] = useState(0);
  const [refreshCount, setRefreshCount] = useState(0);

  const loadLogs = useCallback(async () => {
    setIsLoading(true);
    try {
      await withErrorHandling(
        async () => {
          const response = await fetchWebhookLogs({
            page,
            size: rowsPerPage,
            ...(webhookFilter && { webhookId: webhookFilter }),
            ...(successFilter !== ANY_VALUE && { success: successFilter === 'true' })
          });
          if (response && response.success && response.data) {
            setLogs(response.data.content || response.data.logs?.content || []);
            setTotalLogs(response.data.totalElements || 0);
          } else {
            setLogs([]);
            setTotalLogs(0);
          }
        },
        { errorMessage: t('webhooks.unableToLoadLogs'), showError: true }
      );
    } finally {
      setIsLoading(false);
    }
  }, [withErrorHandling, t, webhookFilter, successFilter, page, rowsPerPage]);

  useEffect(() => {
    loadLogs();
  }, [loadLogs, refreshCount]);

  const describeWebhook = (log) => {
    const webhookId = log.webhook ? log.webhook.id : log.webhookId;
    const webhook = webhooks.find((candidate) => String(candidate.id) === String(webhookId));
    return webhook ? webhook.name : webhookId || t('resourceExplorer.unknown');
  };

  const changeFilter = (setFilter) => (value) => {
    setFilter(value ?? ANY_VALUE);
    setPage(0);
  };

  const renderStatusBadge = (log) => (
    <StatusPill color={log.success ? 'teal' : 'red'}>
      {log.success ? t('webhooks.success') : t('webhooks.failed')}
    </StatusPill>
  );

  const renderRows = () => {
    if (isLoading) {
      return (
        <Table.Tr>
          <Table.Td colSpan={6}>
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
          <Table.Td colSpan={6}>
            <Text c="dimmed" ta="center" py="md">
              {t('webhooks.noLogsFound')}
            </Text>
          </Table.Td>
        </Table.Tr>
      );
    }
    return logs.map((log) => (
      <Table.Tr key={log.id}>
        <Table.Td>{renderStatusBadge(log)}</Table.Td>
        <Table.Td>{formatDate(log.createdAt, DATE_TIME_FORMAT)}</Table.Td>
        <Table.Td>{describeWebhook(log)}</Table.Td>
        <Table.Td>{getEventTypeName(log.eventType)}</Table.Td>
        <Table.Td>{log.statusCode || '-'}</Table.Td>
        <Table.Td ta="right">
          <Tooltip label={t('webhooks.viewDetails')}>
            <ActionIcon variant="subtle" color="gray" aria-label={t('webhooks.viewDetails')} onClick={() => setSelectedLog(log)}>
              <IconEye size={18} />
            </ActionIcon>
          </Tooltip>
        </Table.Td>
      </Table.Tr>
    ));
  };

  return (
    <>
      <div className={classes.toolbar}>
        <Select
          w={220}
          label={t('webhooks.filterByWebhook')}
          allowDeselect={false}
          data={[
            { value: ANY_VALUE, label: t('webhooks.allWebhooks') },
            ...webhooks.map((webhook) => ({ value: String(webhook.id), label: webhook.name }))
          ]}
          value={webhookFilter}
          onChange={changeFilter(setWebhookFilter)}
        />
        <Select
          w={170}
          label={t('webhooks.status')}
          allowDeselect={false}
          data={[
            { value: ANY_VALUE, label: t('webhooks.allStatuses') },
            { value: 'true', label: t('webhooks.success') },
            { value: 'false', label: t('webhooks.failed') }
          ]}
          value={successFilter}
          onChange={changeFilter(setSuccessFilter)}
        />
        <Tooltip label={t('webhooks.refresh')}>
          <ActionIcon
            variant="default"
            size="input-md"
            aria-label={t('webhooks.refresh')}
            loading={isLoading}
            onClick={() => setRefreshCount((count) => count + 1)}
          >
            <IconRefresh size={18} />
          </ActionIcon>
        </Tooltip>
      </div>

      <Paper withBorder>
        <Table.ScrollContainer minWidth={700}>
          <Table highlightOnHover>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t('webhooks.status')}</Table.Th>
                <Table.Th>{t('webhooks.date')}</Table.Th>
                <Table.Th>{t('webhooks.webhook')}</Table.Th>
                <Table.Th>{t('webhooks.eventType')}</Table.Th>
                <Table.Th>{t('webhooks.httpStatus')}</Table.Th>
                <Table.Th ta="right">{t('webhooks.actions')}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>{renderRows()}</Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Paper>

      <TablePager
        totalRows={totalLogs}
        page={page}
        rowsPerPage={rowsPerPage}
        rowsPerPageOptions={ROWS_PER_PAGE_OPTIONS}
        onPageChange={setPage}
        onRowsPerPageChange={(size) => {
          setRowsPerPage(size);
          setPage(0);
        }}
      />

      <Modal
        opened={Boolean(selectedLog)}
        onClose={() => setSelectedLog(null)}
        size="xl"
        title={t('webhooks.logDetails')}
        closeButtonProps={{ 'aria-label': t('common.close') }}
      >
        {selectedLog && (
          <Stack gap="md">
            <DetailRow label={t('webhooks.webhook')}>
              <Text>{describeWebhook(selectedLog)}</Text>
            </DetailRow>
            <DetailRow label={t('webhooks.date')}>
              <Text>{formatDate(selectedLog.createdAt, DATE_TIME_FORMAT)}</Text>
            </DetailRow>
            <DetailRow label={t('webhooks.eventType')}>
              <Badge variant="light">
                {getEventTypeName(selectedLog.eventType)}
              </Badge>
            </DetailRow>
            <DetailRow label={t('webhooks.status')}>{renderStatusBadge(selectedLog)}</DetailRow>
            <DetailRow label={t('webhooks.httpStatus')}>
              <Text>{selectedLog.statusCode || '-'}</Text>
            </DetailRow>
            {selectedLog.resource && (
              <DetailRow label={t('webhooks.resource')}>
                <Text>
                  {selectedLog.resource.name} (ID: {selectedLog.resource.id})
                </Text>
              </DetailRow>
            )}
            <div>
              <Text size="sm" c="dimmed" fw={500} mb={4}>
                {t('webhooks.payload')}
              </Text>
              <pre className={classes.preformatted}>{formatPayload(selectedLog.payload)}</pre>
            </div>
            <div>
              <Text size="sm" c="dimmed" fw={500} mb={4}>
                {t('webhooks.response')}
              </Text>
              <pre className={classes.preformatted}>{selectedLog.response || '-'}</pre>
            </div>
            {selectedLog.retryCount > 0 && (
              <DetailRow label={t('webhooks.retryCount')}>
                <Text>{selectedLog.retryCount}</Text>
              </DetailRow>
            )}
            {selectedLog.nextRetryAt && (
              <DetailRow label={t('webhooks.nextRetryAt')}>
                <Text>{formatDate(selectedLog.nextRetryAt, DATE_TIME_FORMAT)}</Text>
              </DetailRow>
            )}
            <Group justify="flex-end">
              <Button variant="default" onClick={() => setSelectedLog(null)}>
                {t('common.close')}
              </Button>
            </Group>
          </Stack>
        )}
      </Modal>
    </>
  );
};

export default WebhookLogs;
