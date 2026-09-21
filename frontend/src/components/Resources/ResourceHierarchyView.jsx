import React, { useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Alert, Button, Collapse, Group, Paper, Text, Title, UnstyledButton } from '@mantine/core';
import {
  IconChevronDown,
  IconChevronRight,
  IconFolder,
  IconFolderOpen,
  IconGripVertical,
  IconServer
} from '@tabler/icons-react';
import ResourceStatusBadge from './ResourceStatusBadge';
import StatusToast from '../Common/StatusToast';
import { updateResource } from '../../services/resourceService';
import useApiError from '../../hooks/useApiError';
import { parseSpecs, summarizeSpecs } from '../../utils/specParser';
import { joinClassNames } from '../../utils/classNames';
import classes from './ResourceHierarchyView.module.css';

const DRAGGED_RESOURCE_KEY = 'resourceId';

const compareNodesByName = (first, second) => first.resource.name.localeCompare(second.resource.name);

const buildHierarchy = (resources, resourceTypes) => {
  const nodesById = new Map(
    resources.map((resource) => [
      resource.id,
      { resource, resourceType: resourceTypes.find((type) => type.id === resource.typeId), children: [] }
    ])
  );
  const rootNodes = [];
  resources.forEach((resource) => {
    const node = nodesById.get(resource.id);
    const parentNode = resource.parentId ? nodesById.get(resource.parentId) : null;
    if (parentNode) {
      parentNode.children.push(node);
    } else {
      rootNodes.push(node);
    }
  });
  const sortRecursively = (nodes) => {
    nodes.sort(compareNodesByName);
    nodes.forEach((node) => sortRecursively(node.children));
  };
  sortRecursively(rootNodes);
  return rootNodes;
};

const readDraggedResourceId = (dragEvent) => Number.parseInt(dragEvent.dataTransfer.getData(DRAGGED_RESOURCE_KEY), 10);

const HierarchyItem = ({ node, depth, isExpandedByDefault, isAdminView, onResourceSelect, onDropOnto }) => {
  const { t } = useTranslation();
  const { resource, resourceType, children } = node;
  const hasChildren = children.length > 0;
  const [isOpen, setIsOpen] = useState(isExpandedByDefault);
  const [isDragging, setIsDragging] = useState(false);
  const [isDropTarget, setIsDropTarget] = useState(false);

  useEffect(() => {
    setIsOpen(isExpandedByDefault);
  }, [isExpandedByDefault]);

  const dragHandlers = isAdminView
    ? {
        draggable: true,
        onDragStart: (dragEvent) => {
          setIsDragging(true);
          dragEvent.dataTransfer.setData(DRAGGED_RESOURCE_KEY, String(resource.id));
        },
        onDragEnd: () => setIsDragging(false),
        onDragOver: (dragEvent) => {
          dragEvent.preventDefault();
          setIsDropTarget(true);
        },
        onDragLeave: () => setIsDropTarget(false),
        onDrop: (dragEvent) => {
          dragEvent.preventDefault();
          setIsDropTarget(false);
          const draggedResourceId = readDraggedResourceId(dragEvent);
          if (draggedResourceId !== resource.id) onDropOnto(resource, draggedResourceId);
        }
      }
    : {};

  const FolderIcon = isOpen ? IconFolderOpen : IconFolder;

  return (
    <>
      <div
        className={joinClassNames(
          classes.item,
          isAdminView && classes.draggable,
          isDragging && classes.dragging,
          isDropTarget && classes.dropTarget
        )}
        style={{ '--hierarchy-depth': depth, '--resource-type-color': resourceType?.color || 'transparent' }}
        {...dragHandlers}
      >
        {isAdminView && <IconGripVertical size={18} className={classes.grip} />}
        <UnstyledButton className={classes.itemBody} onClick={() => onResourceSelect(resource)}>
          {hasChildren ? (
            <FolderIcon size={22} color="var(--mantine-primary-color-filled)" />
          ) : (
            <IconServer size={22} color="var(--mantine-color-dimmed)" />
          )}
          <div className={classes.itemText}>
            <Text fw={500} truncate="end">
              {resource.name}
            </Text>
            <Text size="sm" c="dimmed" truncate="end">
              {summarizeSpecs(parseSpecs(resource.specs))}
            </Text>
          </div>
          <ResourceStatusBadge status={resource.status} />
        </UnstyledButton>
        {hasChildren && (
          <ActionIcon
            variant="subtle"
            color="gray"
            aria-expanded={isOpen}
            aria-label={t(isOpen ? 'resourceExplorer.hideAttachedDevices' : 'resourceExplorer.showAttachedDevices')}
            onClick={() => setIsOpen(!isOpen)}
          >
            {isOpen ? <IconChevronDown size={18} /> : <IconChevronRight size={18} />}
          </ActionIcon>
        )}
      </div>

      {hasChildren && (
        <Collapse expanded={isOpen}>
          {children.map((child) => (
            <HierarchyItem
              key={child.resource.id}
              node={child}
              depth={depth + 1}
              isExpandedByDefault={isExpandedByDefault}
              isAdminView={isAdminView}
              onResourceSelect={onResourceSelect}
              onDropOnto={onDropOnto}
            />
          ))}
        </Collapse>
      )}
    </>
  );
};

const ResourceHierarchyView = ({
  resources,
  resourceTypes,
  onResourceSelect,
  isAdminView = false,
  onResourceHierarchyUpdated
}) => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const [isEverythingExpanded, setIsEverythingExpanded] = useState(false);
  const [notification, setNotification] = useState(null);

  const hierarchy = useMemo(() => buildHierarchy(resources, resourceTypes), [resources, resourceTypes]);

  const showNotification = (message, severity = 'success') => setNotification({ message, severity });

  const isDescendantOf = (ancestorId, resourceId) => {
    const candidate = resources.find((resource) => resource.id === resourceId);
    if (!candidate) return false;
    if (candidate.id === ancestorId) return true;
    return candidate.parentId ? isDescendantOf(ancestorId, candidate.parentId) : false;
  };

  const saveParent = async (resource, parentId, successMessage, errorMessage) => {
    await withErrorHandling(
      async () => {
        await updateResource(resource.id, { ...resource, parentId });
        showNotification(successMessage);
        if (onResourceHierarchyUpdated) onResourceHierarchyUpdated();
      },
      { errorMessage, showError: true }
    );
  };

  const moveUnderParent = async (targetResource, draggedResourceId) => {
    const draggedResource = resources.find((resource) => resource.id === draggedResourceId);
    if (!draggedResource) {
      showNotification(t('resourceHierarchy.resourceNotFound'), 'error');
      return;
    }
    if (isDescendantOf(draggedResourceId, targetResource.id)) {
      showNotification(t('resourceHierarchy.circularReferenceError'), 'error');
      return;
    }
    if (draggedResource.parentId === targetResource.id) {
      showNotification(t('resourceHierarchy.alreadyParent'), 'info');
      return;
    }
    await saveParent(
      draggedResource,
      targetResource.id,
      t('resourceHierarchy.parentUpdated', { name: draggedResource.name, parent: targetResource.name }),
      t('resourceHierarchy.unableToUpdateParent')
    );
  };

  const moveToTopLevel = async (dragEvent) => {
    dragEvent.preventDefault();
    const draggedResource = resources.find((resource) => resource.id === readDraggedResourceId(dragEvent));
    if (!draggedResource) {
      showNotification(t('resourceHierarchy.resourceNotFound'), 'error');
      return;
    }
    await saveParent(
      draggedResource,
      null,
      t('resourceHierarchy.parentRemoved', { name: draggedResource.name }),
      t('resourceHierarchy.unableToRemoveParent')
    );
  };

  return (
    <Paper withBorder className={classes.container}>
      <Group justify="space-between" p="md" className={classes.header}>
        <Title order={2} size="h4">
          {t('resourceExplorer.resourceHierarchy')}
        </Title>
        <Button variant="default" size="xs" onClick={() => setIsEverythingExpanded(!isEverythingExpanded)}>
          {isEverythingExpanded ? t('resourceExplorer.collapseAll') : t('resourceExplorer.expandAll')}
        </Button>
      </Group>

      {isAdminView && (
        <div className={classes.adminHelp}>
          <Alert color="blue" variant="light">
            {t('resourceHierarchy.dragDropInstructions')}
          </Alert>
          <div
            className={classes.topLevelDropZone}
            onDragOver={(dragEvent) => dragEvent.preventDefault()}
            onDrop={moveToTopLevel}
          >
            <Text size="sm" c="dimmed">
              {t('resourceHierarchy.dropToRemoveParent')}
            </Text>
          </div>
        </div>
      )}

      {hierarchy.length > 0 ? (
        hierarchy.map((node) => (
          <HierarchyItem
            key={node.resource.id}
            node={node}
            depth={0}
            isExpandedByDefault={isEverythingExpanded}
            isAdminView={isAdminView}
            onResourceSelect={onResourceSelect}
            onDropOnto={moveUnderParent}
          />
        ))
      ) : (
        <Text c="dimmed" ta="center" py="xl">
          {t('resourceExplorer.noResourcesFound')}
        </Text>
      )}

      <StatusToast
        message={notification?.message}
        severity={notification?.severity}
        onClose={() => setNotification(null)}
      />
    </Paper>
  );
};

export default ResourceHierarchyView;
