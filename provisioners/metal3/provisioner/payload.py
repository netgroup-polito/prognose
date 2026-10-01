"""The delivery Prognose sends when a booking starts, ends or is cancelled.

contracts/provisioner-payload.schema.json describes the same thing, and a test keeps the two
in agreement. Members this model does not name are ignored rather than refused, so Prognose
can add one without breaking provisioners that do not use it.
"""

from __future__ import annotations

from datetime import datetime

from pydantic import BaseModel, ConfigDict, Field, field_validator

EVENT_START = "EVENT_START"
EVENT_END = "EVENT_END"
EVENT_DELETED = "EVENT_DELETED"


class Delivery(BaseModel):
    model_config = ConfigDict(populate_by_name=True, extra="ignore")

    event_type: str = Field(alias="eventType")
    timestamp: datetime
    event_id: str = Field(alias="eventId")
    webhook_id: int = Field(alias="webhookId")
    event_start: datetime = Field(alias="eventStart")
    event_end: datetime = Field(alias="eventEnd")
    resource_id: int = Field(alias="resourceId")
    resource_name: str = Field(alias="resourceName")
    resource_type: str = Field(alias="resourceType")

    user_id: str | None = Field(None, alias="userId")
    username: str | None = None
    email: str | None = None
    ssh_keys: list[str] = Field(default_factory=list, alias="sshKeys")
    image_url: str | None = Field(None, alias="imageUrl")
    checksum_url: str | None = Field(None, alias="checksumUrl")
    image_format: str | None = Field(None, alias="imageFormat")
    event_title: str | None = Field(None, alias="eventTitle")
    event_description: str | None = Field(None, alias="eventDescription")
    custom_parameters: str | None = Field(None, alias="customParameters")
    resource_specs: str | None = Field(None, alias="resourceSpecs")
    resource_location: str | None = Field(None, alias="resourceLocation")
    site_id: str | None = Field(None, alias="siteId")
    site_name: str | None = Field(None, alias="siteName")

    @field_validator("event_id", mode="before")
    @classmethod
    def identifier_as_text(cls, value: object) -> object:
        return str(value) if isinstance(value, int) else value

    @field_validator("ssh_keys", mode="before")
    @classmethod
    def no_keys_as_empty(cls, value: object) -> object:
        return [] if value is None else value

    def is_under_way(self) -> bool:
        """Whether the booking had started and not yet ended when this was sent."""
        return self.event_start <= self.timestamp < self.event_end
