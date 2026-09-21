import React, { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Paper, Table, Text, UnstyledButton } from '@mantine/core';
import { IconChevronDown, IconChevronUp, IconSelector } from '@tabler/icons-react';
import SpecValues, { toSpecItems } from './SpecValues';
import ResourceStatusBadge, { getResourceStatusLabelKey } from './ResourceStatusBadge';
import { IDENTIFIER_SPEC_KEYS, parseSpecs } from '../../utils/specParser';
import { joinClassNames } from '../../utils/classNames';
import classes from './Resources.module.css';

const SPEC_COLUMN_MINIMUM_WIDTH = 104;

const SortIcon = ({ isActive, order }) => {
  if (!isActive) return <IconSelector size={14} />;
  return order === 'asc' ? <IconChevronUp size={14} /> : <IconChevronDown size={14} />;
};

const ResourceTable = ({ resources, specRows, onResourceSelect }) => {
  const { t } = useTranslation();
  const [orderBy, setOrderBy] = useState('name');
  const [order, setOrder] = useState('asc');

  const columns = [
    { id: 'name', label: t('resourceForm.resourceName'), read: (row) => row.resource.name },
    { id: 'address', label: t('resourceSpecs.address'), read: (row) => row.specs.values.address, isIdentifier: true },
    ...specRows.map((key) => ({
      id: key,
      label: t(`resourceSpecs.${key}`),
      read: (row) => row.specs.values[key],
      isIdentifier: IDENTIFIER_SPEC_KEYS.includes(key),
      isSpecification: true
    })),
    { id: 'location', label: t('resourceExplorer.location'), read: (row) => row.resource.location },
    {
      id: 'status',
      label: t('resourceExplorer.status'),
      read: (row) => t(getResourceStatusLabelKey(row.resource.status))
    }
  ];

  const rows = useMemo(
    () => resources.map((resource) => ({ resource, specs: parseSpecs(resource.specs) })),
    [resources]
  );

  const sortColumn = columns.find((column) => column.id === orderBy) || columns[0];
  const sortedRows = [...rows].sort((first, second) => {
    const comparison = toSpecItems(sortColumn.read(first))
      .join(' ')
      .localeCompare(toSpecItems(sortColumn.read(second)).join(' '), undefined, {
        numeric: true,
        sensitivity: 'base'
      });
    return order === 'asc' ? comparison : -comparison;
  });

  const requestSort = (columnId) => {
    setOrder(orderBy === columnId && order === 'asc' ? 'desc' : 'asc');
    setOrderBy(columnId);
  };

  const renderCell = (column, row) => {
    if (column.id === 'status') {
      return <ResourceStatusBadge status={row.resource.status} />;
    }

    if (column.id === 'name') {
      return (
        <>
          <Text size="sm" fw={600}>
            {row.resource.name}
          </Text>
          {row.specs.remainingText && (
            <Text size="xs" c="dimmed">
              {row.specs.remainingText}
            </Text>
          )}
        </>
      );
    }

    const items = toSpecItems(column.read(row));
    return (
      <Text
        size="sm"
        component="div"
        aria-label={items.length > 0 ? undefined : t('resourceSpecs.notSpecified')}
        className={joinClassNames(
          classes.wrapAnywhere,
          items.length === 0 && classes.missingValue,
          column.isIdentifier && classes.identifier
        )}
      >
        {items.length > 0 ? <SpecValues items={items} /> : '—'}
      </Text>
    );
  };

  return (
    <Paper withBorder>
      <Table.ScrollContainer minWidth={600}>
        <Table highlightOnHover verticalSpacing="xs">
          <Table.Thead>
            <Table.Tr>
              {columns.map((column) => {
                const isActive = orderBy === column.id;
                return (
                  <Table.Th
                    key={column.id}
                    aria-sort={isActive ? (order === 'asc' ? 'ascending' : 'descending') : undefined}
                  >
                    <UnstyledButton className={classes.sortButton} onClick={() => requestSort(column.id)}>
                      {column.label}
                      <SortIcon isActive={isActive} order={order} />
                    </UnstyledButton>
                  </Table.Th>
                );
              })}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {sortedRows.map((row) => (
              <Table.Tr
                key={row.resource.id}
                tabIndex={0}
                className={classes.tableRow}
                onClick={() => onResourceSelect(row.resource)}
                onKeyDown={(keyboardEvent) => {
                  if (keyboardEvent.key === 'Enter') onResourceSelect(row.resource);
                }}
              >
                {columns.map((column) => (
                  <Table.Td
                    key={column.id}
                    miw={column.isSpecification ? SPEC_COLUMN_MINIMUM_WIDTH : undefined}
                    className={column.id === 'status' || column.isIdentifier ? classes.noWrap : undefined}
                  >
                    {renderCell(column, row)}
                  </Table.Td>
                ))}
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Paper>
  );
};

export default ResourceTable;
