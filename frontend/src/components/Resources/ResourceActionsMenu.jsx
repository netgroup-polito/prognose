import React from 'react';
import { useTranslation } from 'react-i18next';
import { ActionIcon, Menu } from '@mantine/core';
import { IconDotsVertical, IconPencil, IconTrash } from '@tabler/icons-react';

const stopClickFromReachingCard = (clickEvent) => clickEvent.stopPropagation();

const ResourceActionsMenu = ({ resourceName, onEdit, onDelete }) => {
  const { t } = useTranslation();

  return (
    <div onClick={stopClickFromReachingCard}>
      <Menu position="bottom-end" withinPortal>
        <Menu.Target>
          <ActionIcon
            variant="subtle"
            color="gray"
            aria-label={t('resourceManagement.resourceActions', { name: resourceName })}
          >
            <IconDotsVertical size={18} />
          </ActionIcon>
        </Menu.Target>
        <Menu.Dropdown onClick={stopClickFromReachingCard}>
          <Menu.Item leftSection={<IconPencil size={16} />} onClick={onEdit}>
            {t('resourceCard.edit')}
          </Menu.Item>
          <Menu.Item color="red" leftSection={<IconTrash size={16} />} onClick={onDelete}>
            {t('resourceCard.delete')}
          </Menu.Item>
        </Menu.Dropdown>
      </Menu>
    </div>
  );
};

export default ResourceActionsMenu;
