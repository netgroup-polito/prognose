import React from 'react';
import { useTranslation } from 'react-i18next';
import StatusPill from '../Common/StatusPill';
import { ResourceStatus } from '../../services/resourceService';

const STATUS_APPEARANCE = {
  [ResourceStatus.ACTIVE]: { labelKey: 'resourceExplorer.active', color: 'teal' },
  [ResourceStatus.MAINTENANCE]: { labelKey: 'resourceExplorer.maintenance', color: 'yellow' },
  [ResourceStatus.UNAVAILABLE]: { labelKey: 'resourceExplorer.unavailable', color: 'red' }
};

const UNKNOWN_STATUS_APPEARANCE = { labelKey: 'resourceExplorer.unknown', color: 'gray' };

/**
 * Gets the translation key naming a resource status.
 * @param {string} status - A ResourceStatus value
 * @returns {string} The translation key
 */
export const getResourceStatusLabelKey = (status) =>
  (STATUS_APPEARANCE[status] || UNKNOWN_STATUS_APPEARANCE).labelKey;

/**
 * Pill naming the status of a resource.
 * @param {Object} props
 * @param {string} props.status - A ResourceStatus value
 * @param {string} [props.size] - Mantine badge size
 * @returns {JSX.Element} The pill
 */
const ResourceStatusBadge = ({ status, size }) => {
  const { t } = useTranslation();
  const { labelKey, color } = STATUS_APPEARANCE[status] || UNKNOWN_STATUS_APPEARANCE;

  return (
    <StatusPill color={color} size={size}>
      {t(labelKey)}
    </StatusPill>
  );
};

export default ResourceStatusBadge;
