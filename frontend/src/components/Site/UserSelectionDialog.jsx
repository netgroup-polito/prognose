import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Avatar,
  Button,
  Center,
  Checkbox,
  Divider,
  Group,
  Loader,
  Modal,
  Pill,
  ScrollArea,
  Stack,
  Switch,
  Text,
  TextInput,
  UnstyledButton
} from '@mantine/core';
import { IconSearch, IconUserPlus } from '@tabler/icons-react';
import { fetchUsers } from '../../services/userService';
import useApiError from '../../hooks/useApiError';
import { describeUserInitials, describeUserName, matchesUserSearch } from '../../utils/userDisplay';
import classes from './Site.module.css';

const LIST_HEIGHT_IN_PIXELS = 300;

const UserSelectionDialog = ({ open, onClose, onSelect, excludeUserIds = [], isAdminSelection = false }) => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const [users, setUsers] = useState([]);
  const [searchTerm, setSearchTerm] = useState('');
  const [isLoading, setIsLoading] = useState(true);
  const [selectedUsers, setSelectedUsers] = useState([]);
  const [isProcessing, setIsProcessing] = useState(false);
  const [processedCount, setProcessedCount] = useState(0);

  const loadUsers = useCallback(async () => {
    setIsLoading(true);
    try {
      await withErrorHandling(async () => setUsers(await fetchUsers()), {
        errorMessage: t('sites.unableToLoadUsers'),
        showError: true
      });
    } finally {
      setIsLoading(false);
    }
  }, [withErrorHandling, t]);

  useEffect(() => {
    if (!open) return;
    setSelectedUsers([]);
    setSearchTerm('');
    setProcessedCount(0);
    loadUsers();
  }, [open, loadUsers]);

  const visibleUsers = useMemo(
    () => users.filter((user) => !excludeUserIds.includes(user.id) && matchesUserSearch(user, searchTerm)),
    [users, excludeUserIds, searchTerm]
  );

  const isSelected = (user) => selectedUsers.some((selectedUser) => selectedUser.id === user.id);
  const areAllVisibleSelected = visibleUsers.length > 0 && visibleUsers.every(isSelected);

  const toggleUser = (user) =>
    setSelectedUsers((previous) =>
      previous.some((selectedUser) => selectedUser.id === user.id)
        ? previous.filter((selectedUser) => selectedUser.id !== user.id)
        : [...previous, user]
    );

  const toggleAllVisible = () =>
    setSelectedUsers((previous) =>
      areAllVisibleSelected
        ? previous.filter((selectedUser) => !visibleUsers.some((user) => user.id === selectedUser.id))
        : [...previous, ...visibleUsers.filter((user) => !previous.some((selectedUser) => selectedUser.id === user.id))]
    );

  const confirmSelection = async () => {
    setIsProcessing(true);
    setProcessedCount(0);
    try {
      for (const [index, user] of selectedUsers.entries()) {
        await onSelect(user);
        setProcessedCount(index + 1);
      }
    } finally {
      setIsProcessing(false);
      onClose();
    }
  };

  const renderUserList = () => {
    if (isLoading) {
      return (
        <Center py="xl">
          <Loader />
        </Center>
      );
    }
    if (visibleUsers.length === 0) {
      return (
        <Text c="dimmed" ta="center" py="xl">
          {searchTerm ? t('sites.noUsersMatchingSearch') : t('sites.noAvailableUsers')}
        </Text>
      );
    }
    return (
      <ScrollArea.Autosize mah={LIST_HEIGHT_IN_PIXELS}>
        {visibleUsers.map((user) => (
          <UnstyledButton
            key={user.id}
            w="100%"
            className={classes.userRow}
            disabled={isProcessing}
            onClick={() => toggleUser(user)}
          >
            <Avatar radius="xl" color={user.role === 'ADMIN' ? 'grape' : 'rack'} variant="filled">
              {describeUserInitials(user)}
            </Avatar>
            <div className={classes.userRowText}>
              <Text size="sm" fw={500} truncate="end">
                {describeUserName(user)}
              </Text>
              <Text size="xs" c="dimmed" truncate="end">
                {user.email}
              </Text>
            </div>
            <Checkbox
              checked={isSelected(user)}
              readOnly
              tabIndex={-1}
              aria-label={describeUserName(user)}
              disabled={isProcessing}
            />
          </UnstyledButton>
        ))}
      </ScrollArea.Autosize>
    );
  };

  return (
    <Modal
      opened={open}
      onClose={onClose}
      closeOnClickOutside={!isProcessing}
      closeOnEscape={!isProcessing}
      withCloseButton={!isProcessing}
      size="lg"
      title={isAdminSelection ? t('sites.selectAdmins') : t('sites.selectUser')}
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      <Stack gap="sm">
        <TextInput
          data-autofocus
          placeholder={t('sites.searchUsers')}
          aria-label={t('sites.searchUsers')}
          leftSection={<IconSearch size={16} />}
          value={searchTerm}
          onChange={(changeEvent) => setSearchTerm(changeEvent.currentTarget.value)}
          disabled={isProcessing}
        />
        <Group justify="space-between">
          <Switch
            label={t('sites.selectAll')}
            checked={areAllVisibleSelected}
            onChange={toggleAllVisible}
            disabled={visibleUsers.length === 0 || isProcessing}
          />
          <Text size="sm" c="dimmed">
            {t('sites.selectedCount', { count: selectedUsers.length })}
          </Text>
        </Group>

        {selectedUsers.length > 0 && (
          <div>
            <Text size="sm" fw={500} mb={4}>
              {t('sites.selectedUsers')}
            </Text>
            <Pill.Group>
              {selectedUsers.map((user) => (
                <Pill key={user.id} withRemoveButton onRemove={() => toggleUser(user)}>
                  {describeUserName(user)}
                </Pill>
              ))}
            </Pill.Group>
          </div>
        )}

        <Divider />
        {renderUserList()}

        {isProcessing && (
          <Group justify="center" gap="xs">
            <Loader size="sm" />
            <Text size="sm">
              {t('sites.processingUsers', { current: processedCount, total: selectedUsers.length })}
            </Text>
          </Group>
        )}

        <Group justify="flex-end" gap="xs" mt="sm">
          <Button variant="default" onClick={onClose} disabled={isProcessing}>
            {t('common.cancel')}
          </Button>
          <Button
            leftSection={<IconUserPlus size={16} />}
            loading={isProcessing}
            disabled={selectedUsers.length === 0}
            onClick={confirmSelection}
          >
            {t('sites.addSelected', { count: selectedUsers.length })}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
};

export default UserSelectionDialog;
