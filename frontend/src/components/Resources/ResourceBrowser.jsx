import React, { useCallback, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Button, Center, Loader, Paper, SegmentedControl, Select, Tabs, Text, TextInput, Title, Tooltip } from '@mantine/core';
import { IconHierarchy, IconLayoutList, IconSearch, IconTable } from '@tabler/icons-react';
import ResourceList from './ResourceList';
import ResourceTable from './ResourceTable';
import ResourceHierarchyView from './ResourceHierarchyView';
import { ResourceStatus } from '../../services/resourceService';
import { parseSpecs } from '../../utils/specParser';
import { HIDDEN_SPEC_KEYS, getSpecRowsForType, resolveTypeName, sortTypeNames } from '../../utils/resourceTypes';
import classes from './Resources.module.css';

const ALL_DEVICE_TYPES = 'all';
const ALL_STATUSES = 'all';

const compareByName = (first, second) =>
  first.name.localeCompare(second.name, undefined, { numeric: true, sensitivity: 'base' });

const VIEW_MODES = [
  { value: 'list', labelKey: 'resourceExplorer.listView', Icon: IconLayoutList },
  { value: 'table', labelKey: 'resourceExplorer.tableView', Icon: IconTable },
  { value: 'hierarchy', labelKey: 'resourceExplorer.hierarchyView', Icon: IconHierarchy }
];

const TabCount = ({ count }) => (
  <Text span size="sm" c="dimmed">
    {count}
  </Text>
);

/**
 * Searchable, filterable view of resources grouped by device type, shared by the
 * resource explorer and the administration page so both always look and behave alike.
 * @param {Object} props - Component properties
 * @param {Array<Object>} props.resources - Every resource to browse
 * @param {Array<Object>} props.resourceTypes - Every known resource type
 * @param {boolean} props.isLoading - Whether the resources are still loading
 * @param {Function} props.onResourceSelect - Called with a resource when it is opened
 * @param {Function} [props.renderCardActions] - Renders extra controls in the corner of each card
 * @param {React.ReactNode} [props.toolbarActions] - Extra controls shown beside the filters
 * @param {boolean} [props.isAdminView] - Enables rearranging the hierarchy by dragging
 * @param {Function} [props.onResourceHierarchyUpdated] - Called after the hierarchy is rearranged
 * @returns {React.ReactElement} The browser
 */
const ResourceBrowser = ({
  resources,
  resourceTypes,
  isLoading,
  onResourceSelect,
  renderCardActions,
  toolbarActions,
  isAdminView = false,
  onResourceHierarchyUpdated
}) => {
  const { t } = useTranslation();
  const [viewMode, setViewMode] = useState('list');
  const [searchTerm, setSearchTerm] = useState('');
  const [statusFilter, setStatusFilter] = useState(ALL_STATUSES);
  const [selectedTypeName, setSelectedTypeName] = useState(null);

  const fallbackTypeName = t('resourceExplorer.unknownType');
  const typeNameOf = useCallback(
    (resource) => resolveTypeName(resource, resourceTypes, fallbackTypeName),
    [resourceTypes, fallbackTypeName]
  );

  const typeNames = useMemo(
    () => sortTypeNames([...new Set(resources.map(typeNameOf))]),
    [resources, typeNameOf]
  );

  const matchingResources = useMemo(() => {
    const query = searchTerm.trim().toLowerCase();
    return resources.filter((resource) => {
      const matchesStatus = statusFilter === ALL_STATUSES || resource.status === statusFilter;
      const specs = parseSpecs(resource.specs);
      const visibleSpecValues = Object.entries(specs.values)
        .filter(([key]) => !HIDDEN_SPEC_KEYS.includes(key))
        .flatMap(([, items]) => items);
      const searchableText = [
        resource.name,
        resource.location,
        resource.siteName,
        specs.remainingText,
        ...visibleSpecValues,
        ...specs.extras.map((extra) => extra.value)
      ]
        .filter(Boolean)
        .join(' ')
        .toLowerCase();
      return matchesStatus && (query === '' || searchableText.includes(query));
    });
  }, [resources, searchTerm, statusFilter]);

  const matchingCountByType = useMemo(
    () =>
      matchingResources.reduce((counts, resource) => {
        const typeName = typeNameOf(resource);
        return { ...counts, [typeName]: (counts[typeName] || 0) + 1 };
      }, {}),
    [matchingResources, typeNameOf]
  );

  const activeTypeName =
    selectedTypeName === ALL_DEVICE_TYPES || typeNames.includes(selectedTypeName)
      ? selectedTypeName
      : typeNames[0] || ALL_DEVICE_TYPES;

  const visibleGroups = useMemo(() => {
    const shownTypeNames = activeTypeName === ALL_DEVICE_TYPES ? typeNames : [activeTypeName];
    return shownTypeNames
      .map((typeName) => ({
        typeName,
        resources: matchingResources.filter((resource) => typeNameOf(resource) === typeName).sort(compareByName)
      }))
      .filter((group) => group.resources.length > 0);
  }, [activeTypeName, typeNames, matchingResources, typeNameOf]);

  const hasActiveFilters = searchTerm.trim() !== '' || statusFilter !== ALL_STATUSES;

  const clearFilters = () => {
    setSearchTerm('');
    setStatusFilter(ALL_STATUSES);
  };

  const renderGroupContent = (group) =>
    viewMode === 'table' ? (
      <ResourceTable
        resources={group.resources}
        specRows={getSpecRowsForType(group.typeName)}
        onResourceSelect={onResourceSelect}
      />
    ) : (
      <ResourceList
        resources={group.resources}
        allResources={resources}
        resourceTypes={resourceTypes}
        onResourceSelect={onResourceSelect}
        renderActions={renderCardActions}
      />
    );

  const renderResults = () => {
    if (visibleGroups.length === 0) {
      return (
        <Paper withBorder p="xl" ta="center">
          <Text>{t('resourceExplorer.noResourcesMatch')}</Text>
          {hasActiveFilters && (
            <Button variant="default" mt="md" onClick={clearFilters}>
              {t('resourceExplorer.clearFilters')}
            </Button>
          )}
        </Paper>
      );
    }

    if (viewMode === 'hierarchy') {
      return (
        <ResourceHierarchyView
          resources={matchingResources}
          resourceTypes={resourceTypes}
          onResourceSelect={onResourceSelect}
          isAdminView={isAdminView}
          onResourceHierarchyUpdated={onResourceHierarchyUpdated}
        />
      );
    }

    if (activeTypeName !== ALL_DEVICE_TYPES) {
      return renderGroupContent(visibleGroups[0]);
    }

    return visibleGroups.map((group) => (
      <section key={group.typeName} className={classes.groupSection}>
        <Title order={2} size="h4" mb="sm">
          {group.typeName}{' '}
          <Text span c="dimmed" fw={400}>
            {group.resources.length}
          </Text>
        </Title>
        {renderGroupContent(group)}
      </section>
    ));
  };

  const statusOptions = [
    { value: ALL_STATUSES, label: t('resourceExplorer.allStatuses') },
    { value: ResourceStatus.ACTIVE, label: t('resourceExplorer.active') },
    { value: ResourceStatus.MAINTENANCE, label: t('resourceExplorer.maintenance') },
    { value: ResourceStatus.UNAVAILABLE, label: t('resourceExplorer.unavailable') }
  ];

  const viewModeOptions = VIEW_MODES.map(({ value, labelKey, Icon }) => ({
    value,
    label: (
      <Tooltip label={t(labelKey)}>
        <Center aria-label={t(labelKey)}>
          <Icon size={18} />
        </Center>
      </Tooltip>
    )
  }));

  return (
    <div>
      <Paper withBorder p="md" className={classes.toolbar}>
        <TextInput
          className={classes.toolbarSearch}
          placeholder={t('resourceExplorer.searchResources')}
          aria-label={t('resourceExplorer.searchResources')}
          leftSection={<IconSearch size={16} />}
          value={searchTerm}
          onChange={(changeEvent) => setSearchTerm(changeEvent.currentTarget.value)}
        />

        <div className={classes.toolbarControls}>
          <Select
            aria-label={t('resourceExplorer.status')}
            data={statusOptions}
            value={statusFilter}
            onChange={(status) => setStatusFilter(status || ALL_STATUSES)}
            allowDeselect={false}
            w={190}
          />

          {toolbarActions}

          <SegmentedControl
            aria-label={t('resourceExplorer.viewMode')}
            value={viewMode}
            onChange={setViewMode}
            data={viewModeOptions}
          />
        </div>
      </Paper>

      {typeNames.length > 1 && viewMode !== 'hierarchy' && (
        <Tabs value={activeTypeName} onChange={(typeName) => typeName && setSelectedTypeName(typeName)} mb="md">
          <Tabs.List aria-label={t('resourceExplorer.deviceType')}>
            {typeNames.map((typeName) => (
              <Tabs.Tab
                key={typeName}
                value={typeName}
                rightSection={<TabCount count={matchingCountByType[typeName] || 0} />}
              >
                {typeName}
              </Tabs.Tab>
            ))}
            <Tabs.Tab value={ALL_DEVICE_TYPES} rightSection={<TabCount count={matchingResources.length} />}>
              {t('resourceExplorer.allDeviceTypes')}
            </Tabs.Tab>
          </Tabs.List>
        </Tabs>
      )}

      {isLoading ? (
        <Center py="xl">
          <Loader />
        </Center>
      ) : (
        renderResults()
      )}
    </div>
  );
};

export default ResourceBrowser;
