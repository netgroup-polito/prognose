import React, { useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import {
  ActionIcon,
  Alert,
  Badge,
  Button,
  Checkbox,
  Group,
  Loader,
  Modal,
  Select,
  Stack,
  Tabs,
  Text,
  TextInput,
  Textarea,
  Title,
  Tooltip
} from '@mantine/core';
import { IconAlertTriangle, IconTrash } from '@tabler/icons-react';
import AvailabilityNotice from './BookingFormSections/AvailabilityNotice';
import PeriodPicker from './BookingFormSections/PeriodPicker';
import ResourcePicker from './BookingFormSections/ResourcePicker';
import { fetchUsers, getSshKeys } from '../../services/userService';
import { fetchResourceTypes } from '../../services/resourceTypeService';
import { fetchActiveIsos, fetchUserFavorites, deleteUserFavorite } from '../../services/isoService';
import { checkEventConflicts } from '../../services/bookingService';
import { ResourceStatus } from '../../services/resourceService';
import { AuthContext } from '../../context/AuthContext';
import useApiError from '../../hooks/useApiError';
import { AVAILABILITY, collectBlockingResourceIds, findConflictingBookings } from '../../utils/bookingAvailability';
import { formatDate } from '../../utils/dateUtils';
import { findChildResources } from '../../utils/resourceRelations';
import { resolveTypeName } from '../../utils/resourceTypes';
import { parseSpecs, summarizeSpecs } from '../../utils/specParser';
import classes from './BookingForm.module.css';

const SERVER_CHECK_DELAY_MILLISECONDS = 500;
const NEW_BOOKING_LEAD_MILLISECONDS = 5 * 60 * 1000;
const NEW_BOOKING_LENGTH_MILLISECONDS = 60 * 60 * 1000;
const DIALOG_WIDTH_IN_PIXELS = 900;

const OS_SELECTION = {
  STANDARD: 'STANDARD',
  FAVORITE: 'FAVORITE',
  CUSTOM: 'CUSTOM'
};

const sanitizeAndValidateUrl = (url) => {
  if (!url) return { valid: false, clean: '' };
  const clean = url.trim().replace(/[<>"';]/g, '');
  if (!clean.startsWith('http://') && !clean.startsWith('https://')) {
    return { valid: false, clean };
  }
  try {
    new URL(clean);
    return { valid: true, clean };
  } catch (error) {
    return { valid: false, clean };
  }
};

const toDate = (value) => (value ? new Date(value) : null);

const FormSection = ({ label, children }) => (
  <div className={classes.section}>
    <Text className={classes.sectionLabel}>{label}</Text>
    <div className={classes.sectionBody}>{children}</div>
  </div>
);

const BookingForm = ({ open, onClose, booking, onSave, onDelete, resources, bookings = [] }) => {
  const { t } = useTranslation();
  const { currentUser, isSiteAdmin } = useContext(AuthContext);
  const { withErrorHandling } = useApiError();
  const navigate = useNavigate();

  const [formData, setFormData] = useState({
    title: '',
    resourceId: '',
    start: null,
    end: null,
    description: '',
    userId: '',
    customParameters: ''
  });

  const [osSelectionType, setOsSelectionType] = useState(OS_SELECTION.STANDARD);
  const [selectedIsoId, setSelectedIsoId] = useState('');
  const [selectedFavoriteId, setSelectedFavoriteId] = useState('');
  const [customImageUrl, setCustomImageUrl] = useState('');
  const [customChecksumUrl, setCustomChecksumUrl] = useState('');
  const [saveAsFavorite, setSaveAsFavorite] = useState(false);
  const [favoriteAlias, setFavoriteAlias] = useState('');

  const [users, setUsers] = useState([]);
  const [resourceTypes, setResourceTypes] = useState([]);
  const [isoImages, setIsoImages] = useState([]);
  const [userFavorites, setUserFavorites] = useState([]);
  const [walletKeys, setWalletKeys] = useState([]);
  const [isLoadingKeys, setIsLoadingKeys] = useState(false);

  const [customParameterValues, setCustomParameterValues] = useState({});
  const [errors, setErrors] = useState({});
  const [useCurrentUser, setUseCurrentUser] = useState(true);
  const [isReadOnly, setIsReadOnly] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [serverAvailability, setServerAvailability] = useState({ periodKey: null, status: AVAILABILITY.CHECKING });
  const [wasTakenWhileEditing, setWasTakenWhileEditing] = useState(false);
  const latestServerCheck = useRef(0);

  const selectedResource = resources.find((resource) => resource.id === formData.resourceId) || null;

  const bookableResources = useMemo(
    () =>
      resources.filter(
        (resource) => resource.status === ResourceStatus.ACTIVE || resource.id === formData.resourceId
      ),
    [resources, formData.resourceId]
  );

  const isServerResource = Boolean(
    selectedResource && resolveTypeName(selectedResource, resourceTypes, '').toLowerCase() === 'server'
  );

  const canUseCustomIso = () => {
    if (!currentUser) return false;
    if (isSiteAdmin && isSiteAdmin()) return true;
    const roles = currentUser.roles || [];
    return roles.includes('custom-iso-uploader') || roles.includes('CUSTOM-ISO-UPLOADER');
  };

  useEffect(() => {
    if (!open) return;
    const loadImages = async () => {
      try {
        setIsoImages(await fetchActiveIsos());
        if (currentUser) {
          try {
            setUserFavorites((await fetchUserFavorites(currentUser.id)) || []);
          } catch (error) {
            setUserFavorites([]);
          }
        }
      } catch (error) {
        console.error('Failed to load operating system images', error);
      }
    };
    loadImages();
  }, [open, currentUser]);

  useEffect(() => {
    if (!open || !currentUser || isReadOnly) return;
    const loadKeys = async () => {
      setIsLoadingKeys(true);
      try {
        const keys = await getSshKeys();
        if (Array.isArray(keys)) setWalletKeys(keys);
      } catch (error) {
        console.error('Failed to load SSH keys', error);
      } finally {
        setIsLoadingKeys(false);
      }
    };
    loadKeys();
  }, [open, currentUser, isReadOnly]);

  useEffect(() => {
    const loadUsers = async () => {
      if (!isSiteAdmin()) return;
      await withErrorHandling(async () => {
        setUsers(await fetchUsers());
      }, { errorMessage: t('errors.unableToLoadUserList'), showError: true });
    };
    loadUsers();
  }, [isSiteAdmin, withErrorHandling, t]);

  useEffect(() => {
    const loadResourceTypes = async () => {
      await withErrorHandling(async () => {
        setResourceTypes(await fetchResourceTypes());
      }, { errorMessage: t('errors.unableToLoadResourceTypes'), showError: true });
    };
    loadResourceTypes();
  }, [withErrorHandling, t]);

  const resetForm = useCallback(() => {
    const start = new Date(Date.now() + NEW_BOOKING_LEAD_MILLISECONDS);
    setFormData({
      title: '',
      resourceId: '',
      start,
      end: new Date(start.getTime() + NEW_BOOKING_LENGTH_MILLISECONDS),
      description: '',
      userId: currentUser?.id || '',
      customParameters: ''
    });
    setOsSelectionType(OS_SELECTION.STANDARD);
    setSelectedIsoId('');
    setSelectedFavoriteId('');
    setCustomImageUrl('');
    setCustomChecksumUrl('');
    setSaveAsFavorite(false);
    setFavoriteAlias('');
    setUseCurrentUser(true);
    setCustomParameterValues({});
    setErrors({});
    setIsReadOnly(false);
    setWasTakenWhileEditing(false);
  }, [currentUser]);

  useEffect(() => {
    if (!booking) {
      resetForm();
      return;
    }

    const isOwnBooking = booking.userId === currentUser?.id;
    setIsReadOnly(!(isOwnBooking || isSiteAdmin()));
    setUseCurrentUser(!(isSiteAdmin() && booking.userId && booking.userId !== currentUser?.id));
    setErrors({});
    setWasTakenWhileEditing(false);

    setFormData({
      id: booking.id,
      title: booking.title || '',
      resourceId: booking.resourceId || '',
      start: toDate(booking.start),
      end: toDate(booking.end),
      description: booking.description || '',
      userId: booking.userId || currentUser?.id || '',
      customParameters: booking.customParameters || '',
      operatingSystem: booking.operatingSystem || ''
    });

    if (booking.osSelectionType) {
      setOsSelectionType(booking.osSelectionType);
      setSelectedIsoId(booking.selectedIsoId || '');
      setSelectedFavoriteId(booking.selectedFavoriteId || '');
      setCustomImageUrl(booking.imageUrl || '');
      setCustomChecksumUrl(booking.checksumUrl || '');
    } else {
      const knownImage = isoImages.find(
        (image) => image.displayName === booking.operatingSystem || image.name === booking.operatingSystem
      );
      if (knownImage) {
        setOsSelectionType(OS_SELECTION.STANDARD);
        setSelectedIsoId(knownImage.id);
      } else if (booking.operatingSystem && (booking.operatingSystem.startsWith('http') || booking.imageUrl)) {
        setOsSelectionType(OS_SELECTION.CUSTOM);
        setCustomImageUrl(booking.imageUrl || booking.operatingSystem);
        setCustomChecksumUrl(booking.checksumUrl || '');
      } else {
        setOsSelectionType(OS_SELECTION.STANDARD);
        setSelectedIsoId('');
      }
    }
    setSaveAsFavorite(false);
    setFavoriteAlias('');

    try {
      const parameters = booking.customParameters ? JSON.parse(booking.customParameters) : {};
      setCustomParameterValues(typeof parameters === 'object' && parameters !== null ? parameters : {});
    } catch (error) {
      setCustomParameterValues({});
    }
  }, [booking, currentUser, isSiteAdmin, isoImages, resetForm]);

  const hasValidPeriod = Boolean(formData.start && formData.end && formData.end > formData.start);
  const periodKey =
    formData.resourceId && hasValidPeriod
      ? `${formData.resourceId}|${formData.start.getTime()}|${formData.end.getTime()}`
      : null;

  const localConflicts = useMemo(
    () =>
      periodKey
        ? findConflictingBookings({
            resourceId: formData.resourceId,
            start: formData.start,
            end: formData.end,
            bookings,
            allResources: resources,
            ignoredBookingId: formData.id
          })
        : [],
    [periodKey, formData.resourceId, formData.start, formData.end, formData.id, bookings, resources]
  );

  const laneBookings = useMemo(() => {
    if (!formData.resourceId) return [];
    const blockingIds = collectBlockingResourceIds(formData.resourceId, resources);
    return bookings.filter((candidate) => candidate.id !== formData.id && blockingIds.has(candidate.resourceId));
  }, [bookings, resources, formData.resourceId, formData.id]);

  const runServerCheck = useCallback(async () => {
    if (!periodKey) return null;
    const checkNumber = latestServerCheck.current + 1;
    latestServerCheck.current = checkNumber;
    setServerAvailability({ periodKey, status: AVAILABILITY.CHECKING });
    try {
      const result = await checkEventConflicts(formData.resourceId, formData.start, formData.end, formData.id);
      const status = result && result.data === true ? AVAILABILITY.FREE : AVAILABILITY.BUSY;
      if (checkNumber === latestServerCheck.current) setServerAvailability({ periodKey, status });
      return status;
    } catch (error) {
      if (checkNumber === latestServerCheck.current) {
        setServerAvailability({ periodKey, status: AVAILABILITY.UNKNOWN });
      }
      return AVAILABILITY.UNKNOWN;
    }
  }, [periodKey, formData.resourceId, formData.start, formData.end, formData.id]);

  useEffect(() => {
    setWasTakenWhileEditing(false);
    if (!open || isReadOnly || !periodKey) return undefined;
    const timer = setTimeout(runServerCheck, SERVER_CHECK_DELAY_MILLISECONDS);
    return () => clearTimeout(timer);
  }, [open, isReadOnly, periodKey, runServerCheck]);

  const availabilityStatus = (() => {
    if (!periodKey) return AVAILABILITY.INCOMPLETE;
    if (wasTakenWhileEditing) return AVAILABILITY.TAKEN;
    if (localConflicts.length > 0) return AVAILABILITY.BUSY;
    if (serverAvailability.periodKey !== periodKey) return AVAILABILITY.CHECKING;
    return serverAvailability.status;
  })();

  const isPeriodBlocked = availabilityStatus === AVAILABILITY.BUSY || availabilityStatus === AVAILABILITY.TAKEN;

  const describeOptionAvailability = useCallback(
    (resource) => {
      if (bookings.length === 0 || !hasValidPeriod) return null;
      const conflicts = findConflictingBookings({
        resourceId: resource.id,
        start: formData.start,
        end: formData.end,
        bookings,
        allResources: resources,
        ignoredBookingId: formData.id
      });
      return conflicts.length > 0 ? AVAILABILITY.BUSY : AVAILABILITY.FREE;
    },
    [bookings, hasValidPeriod, formData.start, formData.end, formData.id, resources]
  );

  const getResourceCustomParameters = () => {
    if (!selectedResource || !selectedResource.typeId) return [];
    const resourceType = resourceTypes.find((type) => type.id === selectedResource.typeId);
    if (!resourceType || !resourceType.customParameters) return [];
    try {
      return JSON.parse(resourceType.customParameters);
    } catch (error) {
      return [];
    }
  };

  const clearError = (name) => {
    if (errors[name]) setErrors((previous) => ({ ...previous, [name]: undefined }));
  };

  const handleFieldChange = (name, value) => {
    if (isReadOnly || isSubmitting) return;
    setFormData((previous) => ({ ...previous, [name]: value }));
    clearError(name);
  };

  const handleResourceChange = (resourceId) => {
    if (isReadOnly || isSubmitting) return;
    setFormData((previous) => ({ ...previous, resourceId }));
    setCustomParameterValues({});
    clearError('resourceId');
  };

  const handlePeriodChange = (start, end) => {
    if (isReadOnly || isSubmitting) return;
    setFormData((previous) => ({ ...previous, start, end }));
    setErrors((previous) => ({ ...previous, start: undefined, end: undefined }));
  };

  const handleCustomParameterChange = (label, value) => {
    if (isReadOnly || isSubmitting) return;
    setCustomParameterValues((previous) => ({ ...previous, [label]: value }));
    clearError(`customParam_${label}`);
  };

  const handleUserSelectionChange = (shouldUseCurrentUser) => {
    if (isReadOnly || isSubmitting) return;
    setUseCurrentUser(shouldUseCurrentUser);
    setFormData((previous) => ({
      ...previous,
      userId: shouldUseCurrentUser ? currentUser?.id || '' : previous.userId !== currentUser?.id ? previous.userId : ''
    }));
  };

  const handleDeleteFavorite = async () => {
    if (!selectedFavoriteId || !window.confirm(t('bookingForm.deleteFavoriteConfirm'))) return;
    await withErrorHandling(async () => {
      await deleteUserFavorite(selectedFavoriteId);
      setUserFavorites((previous) => previous.filter((favorite) => favorite.id !== selectedFavoriteId));
      setSelectedFavoriteId('');
    }, { errorMessage: t('bookingForm.deleteFavoriteError'), showError: true });
  };

  const hasStartMovedIntoPast = () => {
    const startTime = new Date(formData.start).getTime();
    const isUnchangedExistingStart = Boolean(booking?.id) && new Date(booking.start).getTime() === startTime;
    return !isUnchangedExistingStart && startTime < Date.now();
  };

  const validateForm = (bookingUserId) => {
    const newErrors = {};
    if (!formData.title.trim()) newErrors.title = t('bookingForm.titleRequired');
    if (!formData.resourceId) newErrors.resourceId = t('bookingForm.resourceRequired');

    if (isServerResource) {
      if (osSelectionType === OS_SELECTION.STANDARD && !selectedIsoId) {
        newErrors.osSelection = t('bookingForm.osSelectionRequired');
      } else if (osSelectionType === OS_SELECTION.FAVORITE && !selectedFavoriteId) {
        newErrors.osSelection = t('bookingForm.favoriteSelectionRequired');
      } else if (osSelectionType === OS_SELECTION.CUSTOM) {
        if (!sanitizeAndValidateUrl(customImageUrl).valid) newErrors.customImageUrl = t('bookingForm.customImageUrlInvalid');
        if (customChecksumUrl && !sanitizeAndValidateUrl(customChecksumUrl).valid) {
          newErrors.customChecksumUrl = t('bookingForm.customChecksumUrlInvalid');
        }
        if (saveAsFavorite && !favoriteAlias.trim()) newErrors.favoriteAlias = t('bookingForm.favoriteAliasRequired');
      }
    }

    if (!formData.start) {
      newErrors.start = t('bookingForm.startDateRequired');
    } else if (hasStartMovedIntoPast()) {
      newErrors.start = t('bookingForm.startDateInPast');
    }
    if (!formData.end) {
      newErrors.end = t('bookingForm.endDateRequired');
    } else if (formData.start && formData.end <= formData.start) {
      newErrors.end = t('bookingForm.endDateAfterStart');
    }
    if (!bookingUserId) newErrors.userId = t('bookingForm.userRequired');

    getResourceCustomParameters().forEach((parameter) => {
      const value = customParameterValues[parameter.label];
      if (parameter.required && (!value || value.trim() === '')) {
        newErrors[`customParam_${parameter.label}`] = t('bookingForm.customParameterRequired', { label: parameter.label });
      }
    });

    setErrors(newErrors);
    return Object.keys(newErrors).length === 0;
  };

  const buildBookingPayload = (bookingUserId) => {
    const filledParameters = {};
    getResourceCustomParameters().forEach((parameter) => {
      const value = customParameterValues[parameter.label];
      if (value && value.trim() !== '') filledParameters[parameter.label] = value.trim();
    });

    const payload = {
      ...formData,
      userId: bookingUserId,
      customParameters: Object.keys(filledParameters).length > 0 ? JSON.stringify(filledParameters) : '',
      osSelectionType: isServerResource ? osSelectionType : null,
      selectedIsoId: isServerResource && osSelectionType === OS_SELECTION.STANDARD ? selectedIsoId : null,
      selectedFavoriteId: isServerResource && osSelectionType === OS_SELECTION.FAVORITE ? selectedFavoriteId : null,
      customImageUrl:
        isServerResource && osSelectionType === OS_SELECTION.CUSTOM ? sanitizeAndValidateUrl(customImageUrl).clean : null,
      customChecksumUrl:
        isServerResource && osSelectionType === OS_SELECTION.CUSTOM ? sanitizeAndValidateUrl(customChecksumUrl).clean : null,
      customChecksumType: 'sha256',
      saveAsFavorite: isServerResource && osSelectionType === OS_SELECTION.CUSTOM ? saveAsFavorite : false,
      favoriteAlias: isServerResource && osSelectionType === OS_SELECTION.CUSTOM ? favoriteAlias : null
    };
    delete payload.operatingSystem;
    return payload;
  };

  const handleSubmit = async () => {
    const bookingUserId = useCurrentUser && currentUser ? currentUser.id : formData.userId;
    if (!validateForm(bookingUserId) || isPeriodBlocked) return;

    setIsSubmitting(true);
    try {
      const saved = await onSave(buildBookingPayload(bookingUserId));
      if (saved === false) {
        const status = await runServerCheck();
        if (status === AVAILABILITY.BUSY) setWasTakenWhileEditing(true);
      }
    } catch (error) {
      console.error('Error during save:', error);
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleDeleteClick = async () => {
    if (!formData.id) return;
    setIsSubmitting(true);
    try {
      await onDelete(formData.id);
    } finally {
      setIsSubmitting(false);
    }
  };

  const describeUser = (userId) => {
    if (userId === currentUser?.id) {
      return [currentUser.firstName, currentUser.lastName].filter(Boolean).join(' ') || currentUser.username || t('bookingForm.you');
    }
    const user = users.find((candidate) => candidate.id === userId);
    if (!user) return t('bookingForm.unknownUser');
    return [user.firstName, user.lastName].filter(Boolean).join(' ') || user.username || user.name;
  };

  const renderResourceDetails = () => {
    if (!selectedResource) return null;
    const children = findChildResources(selectedResource, resources);
    const parent = selectedResource.parentId
      ? resources.find((resource) => resource.id === selectedResource.parentId)
      : null;
    const summary = [summarizeSpecs(parseSpecs(selectedResource.specs)), selectedResource.location]
      .filter(Boolean)
      .join(', ');

    return (
      <div className={classes.detailLines}>
        {summary && (
          <Text size="sm" c="dimmed">
            {summary}
          </Text>
        )}
        {children.length > 0 && (
          <Text size="sm" c="dimmed">
            {t('bookingForm.attachedDevicesNote', {
              count: children.length,
              names: children.map((child) => child.name).join(', ')
            })}
          </Text>
        )}
        {parent && (
          <Text size="sm" c="dimmed">
            {t('bookingForm.parentNote', { name: parent.name })}
          </Text>
        )}
      </div>
    );
  };

  const renderOsSelection = () => {
    const userCanUseCustom = canUseCustomIso();
    return (
      <Tabs value={osSelectionType} onChange={(selection) => selection && setOsSelectionType(selection)}>
        <Tabs.List grow mb="sm">
          <Tabs.Tab value={OS_SELECTION.STANDARD}>{t('bookingForm.tabPublic')}</Tabs.Tab>
          {userCanUseCustom && (
            <Tabs.Tab value={OS_SELECTION.FAVORITE} disabled={userFavorites.length === 0}>
              {t('bookingForm.tabFavorites')}
            </Tabs.Tab>
          )}
          {userCanUseCustom && <Tabs.Tab value={OS_SELECTION.CUSTOM}>{t('bookingForm.tabCustomUrl')}</Tabs.Tab>}
        </Tabs.List>

        <Tabs.Panel value={OS_SELECTION.STANDARD}>
          <Select
            placeholder={t('bookingForm.selectOfficialImage')}
            aria-label={t('bookingForm.selectOfficialImage')}
            data={isoImages.map((image) => ({ value: String(image.id), label: image.displayName }))}
            value={selectedIsoId ? String(selectedIsoId) : null}
            onChange={(imageId) => {
              setSelectedIsoId(isoImages.find((image) => String(image.id) === imageId)?.id ?? '');
              clearError('osSelection');
            }}
            error={errors.osSelection}
          />
        </Tabs.Panel>

        {userCanUseCustom && (
          <Tabs.Panel value={OS_SELECTION.FAVORITE}>
            <Group align="flex-start" gap="xs" wrap="nowrap">
              <Select
                flex={1}
                placeholder={t('bookingForm.selectFavorite')}
                aria-label={t('bookingForm.selectFavorite')}
                data={userFavorites.map((favorite) => ({ value: String(favorite.id), label: favorite.alias }))}
                value={selectedFavoriteId ? String(selectedFavoriteId) : null}
                onChange={(favoriteId) => {
                  setSelectedFavoriteId(userFavorites.find((favorite) => String(favorite.id) === favoriteId)?.id ?? '');
                  clearError('osSelection');
                }}
                renderOption={({ option }) => {
                  const favorite = userFavorites.find((candidate) => String(candidate.id) === option.value);
                  return (
                    <div className={classes.sectionBody}>
                      <Text size="sm">{favorite.alias}</Text>
                      <Text size="xs" c="dimmed" className={classes.wrapAnywhere}>
                        {favorite.imageUrl}
                      </Text>
                    </div>
                  );
                }}
                error={errors.osSelection}
              />
              <Tooltip label={t('bookingForm.deleteFavoriteTooltip')}>
                <ActionIcon
                  variant="subtle"
                  color="red"
                  size="lg"
                  onClick={handleDeleteFavorite}
                  disabled={!selectedFavoriteId || isSubmitting}
                  aria-label={t('bookingForm.deleteFavoriteTooltip')}
                >
                  <IconTrash size={18} />
                </ActionIcon>
              </Tooltip>
            </Group>
          </Tabs.Panel>
        )}

        {userCanUseCustom && (
          <Tabs.Panel value={OS_SELECTION.CUSTOM}>
            <Stack gap="sm">
              <TextInput
                label={t('bookingForm.customUrlLabel')}
                value={customImageUrl}
                onChange={(changeEvent) => setCustomImageUrl(changeEvent.currentTarget.value)}
                error={errors.customImageUrl}
                description={errors.customImageUrl ? null : t('bookingForm.customUrlHelper')}
                placeholder="https://images.example.org/my-distribution.qcow2"
              />
              <TextInput
                label={t('bookingForm.customChecksumLabel')}
                value={customChecksumUrl}
                onChange={(changeEvent) => setCustomChecksumUrl(changeEvent.currentTarget.value)}
                error={errors.customChecksumUrl}
                description={errors.customChecksumUrl ? null : t('bookingForm.customChecksumHelper')}
              />
              <Checkbox
                label={t('bookingForm.saveToFavorites')}
                checked={saveAsFavorite}
                onChange={(changeEvent) => setSaveAsFavorite(changeEvent.currentTarget.checked)}
              />
              {saveAsFavorite && (
                <TextInput
                  label={t('bookingForm.favoriteAliasLabel')}
                  value={favoriteAlias}
                  onChange={(changeEvent) => setFavoriteAlias(changeEvent.currentTarget.value)}
                  error={errors.favoriteAlias}
                />
              )}
            </Stack>
          </Tabs.Panel>
        )}
      </Tabs>
    );
  };

  const renderCustomParameters = () => {
    const parameters = getResourceCustomParameters();
    if (parameters.length === 0) return null;
    return (
      <FormSection label={t('bookingForm.sectionParameters')}>
        <Stack gap="sm">
          {parameters.map((parameter) => (
            <TextInput
              key={parameter.label}
              label={parameter.label}
              value={customParameterValues[parameter.label] || ''}
              onChange={(changeEvent) => handleCustomParameterChange(parameter.label, changeEvent.currentTarget.value)}
              required={parameter.required}
              error={errors[`customParam_${parameter.label}`]}
              disabled={isSubmitting}
            />
          ))}
        </Stack>
      </FormSection>
    );
  };

  const renderSshAccess = () => {
    if (isLoadingKeys) return <Loader size="sm" />;
    if (walletKeys.length === 0) {
      return (
        <Alert color="yellow" variant="light" icon={<IconAlertTriangle size={18} />} py="xs">
          <Group justify="space-between" gap="sm">
            <Text size="sm" c="inherit">
              {t('bookingForm.sshNoKeys')}
            </Text>
            <Button
              size="xs"
              variant="white"
              color="dark"
              onClick={() => {
                onClose();
                navigate('/profile');
              }}
            >
              {t('bookingForm.sshAddKey')}
            </Button>
          </Group>
        </Alert>
      );
    }
    return (
      <div>
        <Text size="sm" mb="xs">
          {t('bookingForm.sshKeysFoundCount', { count: walletKeys.length })}
        </Text>
        <div className={classes.keyChips}>
          {walletKeys.map((key) => (
            <Badge key={key.id} variant="outline" color="gray" tt="none">
              {key.label}
            </Badge>
          ))}
        </div>
      </div>
    );
  };

  const renderReadOnlyView = () => {
    const knownImage = isoImages.find((image) => image.id === formData.operatingSystem);
    const operatingSystemName = knownImage ? knownImage.displayName : formData.operatingSystem || t('bookingForm.notSpecified');

    return (
      <>
        <Title order={3} size="h4" mb="xs">
          {formData.title}
        </Title>
        <FormSection label={t('bookingForm.resource')}>
          <Text>{selectedResource ? selectedResource.name : t('bookingForm.unknownResource')}</Text>
          {renderResourceDetails()}
        </FormSection>
        {isServerResource && (
          <FormSection label={t('bookingForm.operatingSystem')}>
            <Text>{operatingSystemName}</Text>
          </FormSection>
        )}
        <FormSection label={t('bookingForm.period')}>
          <Text>{formatDate(formData.start, 'dddd D MMMM YYYY')}</Text>
          <Text size="sm">
            {formatDate(formData.start, 'HH:mm')} – {formatDate(formData.end, 'HH:mm')}
          </Text>
        </FormSection>
        <FormSection label={t('bookingForm.bookedBy')}>
          <Text>{describeUser(formData.userId)}</Text>
        </FormSection>
        {formData.description && (
          <FormSection label={t('bookingForm.description')}>
            <Text>{formData.description}</Text>
          </FormSection>
        )}
        <Alert color="blue" variant="light" mt="xs">
          {t('bookingForm.viewingOtherBooking')}
        </Alert>
        <div className={classes.actions}>
          <Button variant="default" onClick={onClose}>
            {t('common.close')}
          </Button>
        </div>
      </>
    );
  };

  const renderEditForm = () => {
    const submitLabel = formData.id
      ? t('bookingForm.saveChanges')
      : selectedResource
      ? t('bookingForm.bookResource', { name: selectedResource.name })
      : t('bookingForm.book');

    return (
      <>
        <FormSection label={t('bookingForm.title')}>
          <TextInput
            data-autofocus={!formData.id || undefined}
            placeholder={t('bookingForm.titlePlaceholder')}
            value={formData.title}
            onChange={(changeEvent) => handleFieldChange('title', changeEvent.currentTarget.value)}
            error={errors.title}
            disabled={isSubmitting}
            aria-label={t('bookingForm.title')}
          />
        </FormSection>

        <FormSection label={t('bookingForm.sectionResource')}>
          <ResourcePicker
            resources={bookableResources}
            resourceTypes={resourceTypes}
            value={formData.resourceId}
            onChange={handleResourceChange}
            describeAvailability={describeOptionAvailability}
            error={errors.resourceId}
            disabled={isSubmitting}
          />
          {renderResourceDetails()}
        </FormSection>

        <FormSection label={t('bookingForm.sectionWhen')}>
          <Stack gap="sm">
            <PeriodPicker
              start={formData.start}
              end={formData.end}
              onChange={handlePeriodChange}
              resourceId={formData.resourceId}
              laneBookings={laneBookings}
              currentUserId={currentUser?.id}
              hasConflict={isPeriodBlocked}
              errors={errors}
              disabled={isSubmitting}
            />
            <AvailabilityNotice status={availabilityStatus} conflicts={localConflicts} currentUserId={currentUser?.id} />
          </Stack>
        </FormSection>

        {isServerResource && <FormSection label={t('bookingForm.operatingSystem')}>{renderOsSelection()}</FormSection>}

        {renderCustomParameters()}

        {isSiteAdmin() && (
          <FormSection label={t('bookingForm.sectionBookFor')}>
            <Stack gap="sm">
              <Select
                aria-label={t('bookingForm.sectionBookFor')}
                allowDeselect={false}
                data={[
                  {
                    value: 'current',
                    label: `${t('bookingForm.bookInMyName')} (${currentUser?.name || currentUser?.username})`
                  },
                  { value: 'other', label: t('bookingForm.bookForAnotherUser') }
                ]}
                value={useCurrentUser ? 'current' : 'other'}
                onChange={(choice) => handleUserSelectionChange(choice === 'current')}
                disabled={isSubmitting}
              />
              {!useCurrentUser && (
                <Select
                  searchable
                  required
                  placeholder={t('bookingForm.selectUser')}
                  aria-label={t('bookingForm.selectUser')}
                  data={users.map((user) => ({
                    value: String(user.id),
                    label: user.name || user.username || `${user.firstName} ${user.lastName}`
                  }))}
                  value={formData.userId ? String(formData.userId) : null}
                  onChange={(userId) =>
                    handleFieldChange('userId', users.find((user) => String(user.id) === userId)?.id ?? '')
                  }
                  error={errors.userId}
                  disabled={isSubmitting}
                />
              )}
            </Stack>
          </FormSection>
        )}

        <FormSection label={t('bookingForm.sectionNotes')}>
          <Textarea
            autosize
            minRows={1}
            placeholder={t('bookingForm.notesPlaceholder')}
            value={formData.description || ''}
            onChange={(changeEvent) => handleFieldChange('description', changeEvent.currentTarget.value)}
            disabled={isSubmitting}
            aria-label={t('bookingForm.description')}
          />
        </FormSection>

        {isServerResource && <FormSection label={t('bookingForm.sectionAccess')}>{renderSshAccess()}</FormSection>}

        <div className={classes.actions}>
          {formData.id && (
            <Button
              variant="subtle"
              color="red"
              onClick={handleDeleteClick}
              disabled={isSubmitting}
              className={classes.deleteAction}
            >
              {t('common.delete')}
            </Button>
          )}
          <Button variant="default" onClick={onClose} disabled={isSubmitting}>
            {t('common.cancel')}
          </Button>
          <Button onClick={handleSubmit} loading={isSubmitting} disabled={isPeriodBlocked}>
            {submitLabel}
          </Button>
        </div>
      </>
    );
  };

  const dialogTitle = isReadOnly
    ? t('bookingForm.bookingDetails')
    : formData.id
    ? t('bookingForm.editBooking')
    : t('bookingForm.newBooking');

  return (
    <Modal
      opened={open}
      onClose={onClose}
      size={DIALOG_WIDTH_IN_PIXELS}
      title={<Text fw={600} size="lg">{dialogTitle}</Text>}
      closeButtonProps={{ 'aria-label': t('common.close') }}
    >
      {isReadOnly ? renderReadOnlyView() : renderEditForm()}
    </Modal>
  );
};

export default BookingForm;
