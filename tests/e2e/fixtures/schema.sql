-- The database schema, as Hibernate creates it.
--
-- Dumped with pg_dump --schema-only from a database the Java backend had just built for
-- itself: application-pro.yml sets ddl-auto: update, so Java makes its own tables on first
-- start and always has. Nothing in this repository has ever written a migration.
--
-- The Go service does not do that. It reads information_schema and refuses to start if a
-- column is missing, which is the right instinct against a schema two services share — but
-- it means an empty database is a database the Go service cannot bootstrap. So the stack
-- applies this file before anything connects, and both backends find what they expect.
--
-- Refresh it the way it was made:
--   pg_dump -U prognose_user -d prognosedb --schema-only --no-owner --no-privileges
-- against a database a current Java backend has started against, and read the diff. A
-- change here means the shared schema moved, which is the one thing the event processor
-- can still do under a running Go service.

--
-- PostgreSQL database dump
--

\restrict QdmMmUW1J0BG0wBcX5A6UuLtcXu5db4albNhMxqDz8xsbTnvRQyQ3fAdAWxlK56

-- Dumped from database version 15.19
-- Dumped by pg_dump version 15.19

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: audit_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.audit_logs (
    id bigint NOT NULL,
    action character varying(50) NOT NULL,
    details character varying(4000),
    entity_id character varying(255),
    entity_type character varying(50),
    log_type character varying(50) NOT NULL,
    severity character varying(255) NOT NULL,
    site_name character varying(255),
    "timestamp" timestamp(6) without time zone NOT NULL,
    username character varying(255),
    CONSTRAINT audit_logs_action_check CHECK (((action)::text = ANY (ARRAY[('CREATE'::character varying)::text, ('DELETE'::character varying)::text, ('UPDATE'::character varying)::text]))),
    CONSTRAINT audit_logs_log_type_check CHECK (((log_type)::text = ANY (ARRAY[('USER'::character varying)::text, ('ADMIN'::character varying)::text]))),
    CONSTRAINT audit_logs_severity_check CHECK (((severity)::text = ANY (ARRAY[('INFO'::character varying)::text, ('WARNING'::character varying)::text, ('ERROR'::character varying)::text])))
);


--
-- Name: audit_logs_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.audit_logs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: audit_logs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.audit_logs_id_seq OWNED BY public.audit_logs.id;


--
-- Name: events; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.events (
    id bigint NOT NULL,
    created_at timestamp(6) without time zone,
    updated_at timestamp(6) without time zone,
    checksum_type character varying(20),
    checksum_url text,
    custom_parameters text,
    deleted boolean NOT NULL,
    description character varying(500),
    end_time timestamp(6) without time zone NOT NULL,
    end_notified_at timestamp(6) without time zone,
    image_url text,
    keycloak_id character varying(255),
    operating_system character varying(255),
    start_time timestamp(6) without time zone NOT NULL,
    start_notified_at timestamp(6) without time zone,
    title character varying(100),
    resource_id bigint NOT NULL
);


--
-- Name: events_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.events_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: events_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.events_id_seq OWNED BY public.events.id;


--
-- Name: iso_images; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.iso_images (
    id bigint NOT NULL,
    checksum_type character varying(20),
    checksum_url text,
    display_name character varying(255),
    image_url text,
    is_active boolean,
    name character varying(255)
);


--
-- Name: iso_images_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.iso_images_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: iso_images_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.iso_images_id_seq OWNED BY public.iso_images.id;


--
-- Name: notifications; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notifications (
    id bigint NOT NULL,
    created_at timestamp(6) without time zone,
    updated_at timestamp(6) without time zone,
    keycloak_id character varying(255),
    message character varying(500),
    read boolean NOT NULL,
    type character varying(255),
    CONSTRAINT notifications_type_check CHECK (((type)::text = ANY (ARRAY[('INFO'::character varying)::text, ('SUCCESS'::character varying)::text, ('WARNING'::character varying)::text, ('ERROR'::character varying)::text])))
);


--
-- Name: notifications_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.notifications_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: notifications_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.notifications_id_seq OWNED BY public.notifications.id;


--
-- Name: resource_types; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.resource_types (
    id bigint NOT NULL,
    created_at timestamp(6) without time zone,
    updated_at timestamp(6) without time zone,
    color character varying(7),
    custom_parameters text,
    name character varying(50),
    site_id character varying(255)
);


--
-- Name: resource_types_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.resource_types_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: resource_types_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.resource_types_id_seq OWNED BY public.resource_types.id;


--
-- Name: resources; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.resources (
    id bigint NOT NULL,
    created_at timestamp(6) without time zone,
    updated_at timestamp(6) without time zone,
    location character varying(100),
    name character varying(100),
    site_id character varying(255),
    specs character varying(255),
    status character varying(255),
    parent_id bigint,
    type_id bigint NOT NULL,
    CONSTRAINT resources_status_check CHECK (((status)::text = ANY (ARRAY[('ACTIVE'::character varying)::text, ('MAINTENANCE'::character varying)::text, ('UNAVAILABLE'::character varying)::text])))
);


--
-- Name: resources_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.resources_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: resources_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.resources_id_seq OWNED BY public.resources.id;


--
-- Name: ssh_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ssh_keys (
    id bigint NOT NULL,
    created_at timestamp(6) without time zone NOT NULL,
    created_by character varying(255) NOT NULL,
    label character varying(255),
    ssh_key character varying(4000) NOT NULL,
    updated_at timestamp(6) without time zone NOT NULL,
    updated_by character varying(255) NOT NULL,
    user_id character varying(255) NOT NULL
);


--
-- Name: ssh_keys_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.ssh_keys_seq
    START WITH 1
    INCREMENT BY 50
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: user_iso_favorites; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_iso_favorites (
    id bigint NOT NULL,
    alias character varying(255),
    checksum_url text NOT NULL,
    created_at timestamp(6) without time zone,
    image_url text NOT NULL,
    user_id character varying(255) NOT NULL
);


--
-- Name: user_iso_favorites_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.user_iso_favorites_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: user_iso_favorites_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.user_iso_favorites_id_seq OWNED BY public.user_iso_favorites.id;


--
-- Name: webhook_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.webhook_configs (
    id bigint NOT NULL,
    created_at timestamp(6) without time zone,
    updated_at timestamp(6) without time zone,
    enabled boolean NOT NULL,
    event_type character varying(255),
    include_sub_resources boolean NOT NULL,
    max_retries integer NOT NULL,
    name character varying(100),
    retry_delay_seconds integer NOT NULL,
    secret character varying(255),
    site_id character varying(255),
    url character varying(255),
    resource_id bigint,
    resource_type_id bigint,
    CONSTRAINT webhook_configs_event_type_check CHECK (((event_type)::text = ANY (ARRAY[('EVENT_CREATED'::character varying)::text, ('EVENT_UPDATED'::character varying)::text, ('EVENT_DELETED'::character varying)::text, ('EVENT_START'::character varying)::text, ('EVENT_END'::character varying)::text, ('RESOURCE_CREATED'::character varying)::text, ('RESOURCE_UPDATED'::character varying)::text, ('RESOURCE_STATUS_CHANGED'::character varying)::text, ('RESOURCE_DELETED'::character varying)::text, ('ALL'::character varying)::text])))
);


--
-- Name: webhook_configs_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.webhook_configs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: webhook_configs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.webhook_configs_id_seq OWNED BY public.webhook_configs.id;


--
-- Name: webhook_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.webhook_logs (
    id bigint NOT NULL,
    created_at timestamp(6) without time zone,
    updated_at timestamp(6) without time zone,
    event_type character varying(255),
    next_retry_at timestamp(6) without time zone,
    payload text,
    response text,
    retry_count integer NOT NULL,
    status_code integer,
    success boolean NOT NULL,
    resource_id bigint,
    webhook_id bigint,
    CONSTRAINT webhook_logs_event_type_check CHECK (((event_type)::text = ANY (ARRAY[('EVENT_CREATED'::character varying)::text, ('EVENT_UPDATED'::character varying)::text, ('EVENT_DELETED'::character varying)::text, ('EVENT_START'::character varying)::text, ('EVENT_END'::character varying)::text, ('RESOURCE_CREATED'::character varying)::text, ('RESOURCE_UPDATED'::character varying)::text, ('RESOURCE_STATUS_CHANGED'::character varying)::text, ('RESOURCE_DELETED'::character varying)::text, ('ALL'::character varying)::text])))
);


--
-- Name: webhook_logs_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

CREATE SEQUENCE public.webhook_logs_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1;


--
-- Name: webhook_logs_id_seq; Type: SEQUENCE OWNED BY; Schema: public; Owner: -
--

ALTER SEQUENCE public.webhook_logs_id_seq OWNED BY public.webhook_logs.id;


--
-- Name: audit_logs id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs ALTER COLUMN id SET DEFAULT nextval('public.audit_logs_id_seq'::regclass);


--
-- Name: events id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.events ALTER COLUMN id SET DEFAULT nextval('public.events_id_seq'::regclass);


--
-- Name: iso_images id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iso_images ALTER COLUMN id SET DEFAULT nextval('public.iso_images_id_seq'::regclass);


--
-- Name: notifications id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications ALTER COLUMN id SET DEFAULT nextval('public.notifications_id_seq'::regclass);


--
-- Name: resource_types id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resource_types ALTER COLUMN id SET DEFAULT nextval('public.resource_types_id_seq'::regclass);


--
-- Name: resources id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resources ALTER COLUMN id SET DEFAULT nextval('public.resources_id_seq'::regclass);


--
-- Name: user_iso_favorites id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_iso_favorites ALTER COLUMN id SET DEFAULT nextval('public.user_iso_favorites_id_seq'::regclass);


--
-- Name: webhook_configs id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webhook_configs ALTER COLUMN id SET DEFAULT nextval('public.webhook_configs_id_seq'::regclass);


--
-- Name: webhook_logs id; Type: DEFAULT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webhook_logs ALTER COLUMN id SET DEFAULT nextval('public.webhook_logs_id_seq'::regclass);


--
-- Name: audit_logs audit_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);


--
-- Name: events events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.events
    ADD CONSTRAINT events_pkey PRIMARY KEY (id);


--
-- Name: iso_images iso_images_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iso_images
    ADD CONSTRAINT iso_images_pkey PRIMARY KEY (id);


--
-- Name: notifications notifications_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notifications
    ADD CONSTRAINT notifications_pkey PRIMARY KEY (id);


--
-- Name: resource_types resource_types_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resource_types
    ADD CONSTRAINT resource_types_pkey PRIMARY KEY (id);


--
-- Name: resources resources_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resources
    ADD CONSTRAINT resources_pkey PRIMARY KEY (id);


--
-- Name: ssh_keys ssh_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ssh_keys
    ADD CONSTRAINT ssh_keys_pkey PRIMARY KEY (id);


--
-- Name: iso_images uk_qq5seo3tqe5pf3joak2m2nkiy; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.iso_images
    ADD CONSTRAINT uk_qq5seo3tqe5pf3joak2m2nkiy UNIQUE (name);


--
-- Name: user_iso_favorites user_iso_favorites_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_iso_favorites
    ADD CONSTRAINT user_iso_favorites_pkey PRIMARY KEY (id);


--
-- Name: webhook_configs webhook_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webhook_configs
    ADD CONSTRAINT webhook_configs_pkey PRIMARY KEY (id);


--
-- Name: webhook_logs webhook_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webhook_logs
    ADD CONSTRAINT webhook_logs_pkey PRIMARY KEY (id);


--
-- Name: resources fk1cuogkvouq0kh7idcj8717jgr; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resources
    ADD CONSTRAINT fk1cuogkvouq0kh7idcj8717jgr FOREIGN KEY (parent_id) REFERENCES public.resources(id);


--
-- Name: webhook_configs fk3sf2g5t89fm8ko14lb80lbmfb; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webhook_configs
    ADD CONSTRAINT fk3sf2g5t89fm8ko14lb80lbmfb FOREIGN KEY (resource_type_id) REFERENCES public.resource_types(id);


--
-- Name: webhook_logs fk5xunn0jemfkwiaodvkx3wis26; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webhook_logs
    ADD CONSTRAINT fk5xunn0jemfkwiaodvkx3wis26 FOREIGN KEY (webhook_id) REFERENCES public.webhook_configs(id);


--
-- Name: webhook_configs fk8dst0hma1rrnx98hbvyacuiiv; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webhook_configs
    ADD CONSTRAINT fk8dst0hma1rrnx98hbvyacuiiv FOREIGN KEY (resource_id) REFERENCES public.resources(id);


--
-- Name: webhook_logs fk9ybx5oi0g410l3do7g4a88ub7; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webhook_logs
    ADD CONSTRAINT fk9ybx5oi0g410l3do7g4a88ub7 FOREIGN KEY (resource_id) REFERENCES public.resources(id);


--
-- Name: events fkem1rqfe4bk5rq0fgg98dwakth; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.events
    ADD CONSTRAINT fkem1rqfe4bk5rq0fgg98dwakth FOREIGN KEY (resource_id) REFERENCES public.resources(id);


--
-- Name: resources fkogxcdp1pf7qdnxx6qlepfhrc8; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.resources
    ADD CONSTRAINT fkogxcdp1pf7qdnxx6qlepfhrc8 FOREIGN KEY (type_id) REFERENCES public.resource_types(id);


--
-- PostgreSQL database dump complete
--

\unrestrict QdmMmUW1J0BG0wBcX5A6UuLtcXu5db4albNhMxqDz8xsbTnvRQyQ3fAdAWxlK56

