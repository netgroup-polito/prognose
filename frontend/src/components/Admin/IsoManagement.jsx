import React, { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  ActionIcon,
  Badge,
  Button,
  Group,
  Paper,
  SimpleGrid,
  Stack,
  Table,
  Text,
  TextInput,
  Title
} from '@mantine/core';
import { IconCirclePlus, IconDeviceDesktop, IconLink, IconShieldCheck, IconTrash } from '@tabler/icons-react';
import CopyBox from '../Common/CopyBox';
import StatusPill from '../Common/StatusPill';
import { deleteIso, fetchAllIsosAdmin, saveIso } from '../../services/isoService';
import useApiError from '../../hooks/useApiError';
import classes from './Admin.module.css';

const WEB_ADDRESS_PATTERN = /^(https?:\/\/)/;

const EMPTY_IMAGE = {
  name: '',
  displayName: '',
  imageUrl: '',
  checksumUrl: '',
  checksumType: 'sha256',
  active: true
};

const isInvalidWebAddress = (address) => address.length > 0 && !WEB_ADDRESS_PATTERN.test(address);

const IsoManagement = () => {
  const { t } = useTranslation();
  const { withErrorHandling } = useApiError();
  const [images, setImages] = useState([]);
  const [newImage, setNewImage] = useState(EMPTY_IMAGE);
  const [isSubmitting, setIsSubmitting] = useState(false);

  const loadImages = useCallback(async () => {
    await withErrorHandling(async () => {
      setImages(await fetchAllIsosAdmin());
    });
  }, [withErrorHandling]);

  useEffect(() => {
    loadImages();
  }, [loadImages]);

  const updateNewImage = (field) => (changeEvent) =>
    setNewImage({ ...newImage, [field]: changeEvent.currentTarget.value });

  const handleSave = async (submitEvent) => {
    submitEvent.preventDefault();
    if (isInvalidWebAddress(newImage.imageUrl)) {
      window.alert(t('isoManagement.alertUrlInvalid'));
      return;
    }
    setIsSubmitting(true);
    try {
      await withErrorHandling(async () => {
        await saveIso(newImage);
        setNewImage(EMPTY_IMAGE);
        await loadImages();
      });
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleDelete = async (imageId) => {
    if (!window.confirm(t('isoManagement.confirmDelete'))) return;
    await withErrorHandling(async () => {
      await deleteIso(imageId);
      await loadImages();
    });
  };

  const describeAddressHelp = (address, validHelpKey) =>
    isInvalidWebAddress(address) ? null : t(validHelpKey);

  const describeAddressError = (address) =>
    isInvalidWebAddress(address) ? t('isoManagement.urlMustStartWithHttp') : null;

  return (
    <div className={classes.page}>
      <Title order={2} size="h3" mb={4}>
        <Group gap="xs" component="span">
          <IconDeviceDesktop size={24} />
          {t('isoManagement.title')}
        </Group>
      </Title>
      <Text size="sm" c="dimmed" mb="lg">
        {t('isoManagement.subtitle')}
      </Text>

      <Paper withBorder p="md" mb="xl" component="form" onSubmit={handleSave}>
        <Text fw={600} mb="sm">
          {t('isoManagement.addIsoTitle')}
        </Text>
        <Stack gap="sm">
          <SimpleGrid cols={{ base: 1, md: 2 }}>
            <TextInput
              label={t('isoManagement.internalIdLabel')}
              description={t('isoManagement.internalIdHelper')}
              required
              value={newImage.name}
              onChange={updateNewImage('name')}
              disabled={isSubmitting}
            />
            <TextInput
              label={t('isoManagement.displayNameLabel')}
              description={t('isoManagement.displayNameHelper')}
              required
              value={newImage.displayName}
              onChange={updateNewImage('displayName')}
              disabled={isSubmitting}
            />
          </SimpleGrid>
          <SimpleGrid cols={{ base: 1, md: 2 }}>
            <TextInput
              label={t('isoManagement.imageUrlLabel')}
              description={describeAddressHelp(newImage.imageUrl, 'isoManagement.urlDirectFile')}
              required
              placeholder="http://192.168.1.50/images/ubuntu.qcow2"
              rightSection={<IconLink size={16} />}
              value={newImage.imageUrl}
              onChange={updateNewImage('imageUrl')}
              error={describeAddressError(newImage.imageUrl)}
              disabled={isSubmitting}
            />
            <TextInput
              label={t('isoManagement.checksumUrlLabel')}
              description={describeAddressHelp(newImage.checksumUrl, 'isoManagement.optionalRecommended')}
              placeholder="http://.../SHA256SUMS"
              value={newImage.checksumUrl}
              onChange={updateNewImage('checksumUrl')}
              error={describeAddressError(newImage.checksumUrl)}
              disabled={isSubmitting}
            />
          </SimpleGrid>
          <Group justify="flex-end">
            <Button
              type="submit"
              leftSection={<IconCirclePlus size={18} />}
              disabled={isSubmitting || isInvalidWebAddress(newImage.imageUrl)}
            >
              {isSubmitting ? t('isoManagement.verifyingAndSaving') : t('isoManagement.addIsoButton')}
            </Button>
          </Group>
        </Stack>
      </Paper>

      <Paper withBorder>
        <Table.ScrollContainer minWidth={800}>
          <Table highlightOnHover verticalSpacing="sm">
            <Table.Thead>
              <Table.Tr>
                <Table.Th>{t('isoManagement.table.id')}</Table.Th>
                <Table.Th>{t('isoManagement.table.name')}</Table.Th>
                <Table.Th>{t('isoManagement.table.urlConfig')}</Table.Th>
                <Table.Th ta="center">{t('isoManagement.table.status')}</Table.Th>
                <Table.Th ta="right">{t('isoManagement.table.actions')}</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {images.length === 0 ? (
                <Table.Tr>
                  <Table.Td colSpan={5}>
                    <Text c="dimmed" ta="center" py="lg">
                      {t('isoManagement.noImagesConfigured')}
                    </Text>
                  </Table.Td>
                </Table.Tr>
              ) : (
                images.map((image) => (
                  <Table.Tr key={image.id}>
                    <Table.Td className={classes.noWrapCell}>
                      <Badge variant="default" ff="monospace">
                        {image.name}
                      </Badge>
                    </Table.Td>
                    <Table.Td fw={500} className={classes.noWrapCell}>
                      {image.displayName}
                    </Table.Td>
                    <Table.Td className={classes.addressCell}>
                      <Stack gap={6}>
                        {image.imageUrl ? (
                          <CopyBox value={image.imageUrl} copyLabel={t('isoManagement.copyImageUrl')} />
                        ) : (
                          <Text size="sm" c="dimmed">
                            {t('isoManagement.missingUrl')}
                          </Text>
                        )}
                        {image.checksumUrl && (
                          <>
                            <Group gap={6} wrap="nowrap">
                              <IconShieldCheck size={14} color="var(--mantine-color-teal-filled)" />
                              <Text size="xs" c="dimmed">
                                {t('isoManagement.checksumOk')}
                              </Text>
                            </Group>
                            <CopyBox
                              value={image.checksumUrl}
                              copyLabel={t('isoManagement.copyChecksumUrl')}
                              size="xs"
                            />
                          </>
                        )}
                      </Stack>
                    </Table.Td>
                    <Table.Td ta="center" className={classes.noWrapCell}>
                      <StatusPill color={image.imageUrl ? 'teal' : 'red'}>
                        {image.imageUrl ? t('isoManagement.statusActive') : t('isoManagement.statusIncomplete')}
                      </StatusPill>
                    </Table.Td>
                    <Table.Td ta="right" className={classes.noWrapCell}>
                      <ActionIcon
                        variant="subtle"
                        color="red"
                        aria-label={t('common.delete')}
                        onClick={() => handleDelete(image.id)}
                      >
                        <IconTrash size={18} />
                      </ActionIcon>
                    </Table.Td>
                  </Table.Tr>
                ))
              )}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      </Paper>
    </div>
  );
};

export default IsoManagement;
