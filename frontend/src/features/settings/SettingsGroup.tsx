import { useId, useState, type ReactNode, type Ref } from "react";
import { Icon } from "../../shared/ui/Icon";

interface SettingsGroupProps {
  title: string;
  headingRef?: Ref<HTMLHeadingElement>;
  initiallyOpen: boolean;
  children: ReactNode;
}

/** En móvil se pliega sin desmontar los formularios ni perder sus borradores. */
export function SettingsGroup({ title, headingRef, initiallyOpen, children }: SettingsGroupProps) {
  const id = useId();
  const [open, setOpen] = useState(initiallyOpen);
  return (
    <section className="settings-section" aria-labelledby={id}>
      <h2 id={id} aria-label={title} className="settings-heading" ref={headingRef} tabIndex={-1}>
        <span>{title}</span>
        <button
          type="button"
          aria-expanded={open}
          aria-controls={`${id}-panel`}
          onClick={() => {
            setOpen(!open);
          }}
        >
          {title}
          <Icon name="next" />
        </button>
      </h2>
      <div id={`${id}-panel`} className="settings-panel" data-open={open}>
        {children}
      </div>
    </section>
  );
}
