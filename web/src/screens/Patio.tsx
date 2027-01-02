export type Scene = "school" | "books" | "football" | "sports" | "solidarity" | "kite";

function Foreground({ scene }: { scene: Scene }) {
  switch (scene) {
    case "books":
      return (
        <g>
          <path fill="var(--art-ink)" d="M62 433q173-42 440-11l122 33H77zM133 348h338l-9 98h-26l-5-77H171l-7 70h-24z"/>
          <path fill="var(--art-butter)" d="M100 340l338-29 73 32-41 64-188-23-158 19z"/>
          <path fill="var(--art-lilac)" d="M100 340l411 3-12 21-381 1z"/>
          <path fill="var(--art-ink)" d="M133 314h115v28H133zm18-32 89-7 3 35-89 6zm111 15-12-83 18-2 13 82zm97 30 119-8 2 24-121 2z"/>
          <path fill="var(--art-paper)" d="M143 320h105v15H143zm9-32 81-7 1 21-81 7zm216 42 110-6v13l-110 2z"/>
          <path fill="var(--art-berry)" d="M147 261l89 6-2 14-89-5zm211 41h97v21h-97zm-92 41-14-109 27-4 11 111z"/>
          <path fill="var(--art-lilac)" d="M290 342l-10-90 27-2 7 91zm88-48 71-22 7 21-73 19z"/>
          <path fill="var(--art-orange)" d="M314 341l20-100 25 4-21 97z"/>
          <path fill="var(--art-butter)" d="M254 247l25-4 1 7-25 4zm30 24 25-1 1 7-26 1zm44-5 25 6-2 9-25-7z"/>
        </g>
      );
    case "football":
      return (
        <g>
          <path fill="#26715c" d="M151 312 800 295v185H0z"/>
          <path fill="#419570" d="M212 310l110-3-72 173H78zm222-5 107-3 39 178H411zm214-6 107-3 45 47v137h-36z"/>
          <g stroke="var(--art-paper)" strokeWidth="5" fill="none">
            <path d="M51 442 166 325l583-15 80 121zm442-126 15 120M130 360l111-2-27 44-125 2m681-60-106 2 22 45 115-2"/>
            <ellipse cx="500" cy="368" rx="85" ry="29"/>
          </g>
          <ellipse fill="var(--art-ink)" cx="300" cy="422" rx="132" ry="14"/>
          <g transform="translate(293 308) rotate(-13)" stroke="var(--art-ink)" strokeWidth="6" strokeLinejoin="round">
            <circle r="113" fill="var(--art-paper)"/>
            <path fill="none" d="M0 0V-96M0 0l94-26M0 0l58 83M0 0l-60 83M0 0l-94-26"/>
            <path fill="var(--art-ink)" d="M0-40 39-12 25 34h-50l-14-46zM-38-105Q0-119 38-105L0-79zM83-72l-6 50 34 20q-1-42-28-70M-83-72l6 50-34 20q1-42 28-70M24 108l22-41 42 1q-24 33-64 40M-24 108l-22-41-42 1q24 33 64 40"/>
          </g>
        </g>
      );
    case "sports":
      return (
        <g stroke="var(--art-ink)" strokeWidth="6" strokeLinejoin="round">
          <path fill="var(--art-lilac)" d="M85 425v-91l389-9 8 90z"/>
          <path fill="var(--art-butter)" d="M211 423V282l132-3 7 140z"/>
          <path fill="var(--art-ink)" d="M251 334l28-23h14v78h-22v-50l-12 9z"/>
          <path fill="var(--art-berry)" d="M169 83h61l52 86 42-92 61-3-77 151-54 2z"/>
          <circle cx="282" cy="218" r="66" fill="var(--art-orange)"/>
          <path fill="var(--art-butter)" d="M282 171l15 30 35 3-26 24 7 34-31-16-32 16 7-34-26-24 36-3z"/>
        </g>
      );
    case "solidarity":
      return (
        <g stroke="var(--art-ink)" strokeWidth="7">
          <path fill="var(--art-berry)" d="M284 325Q45 155 190 111q68-19 94 45 40-86 121-36 95 74-121 205Z"/>
          <path fill="var(--art-butter)" d="M65 361l120-66q27-15 57-5l84 27q25 21-18 34l110-46q57-13 31 28L314 409l-157 4-47 31z"/>
          <path fill="none" d="M308 351l-89-10"/>
        </g>
      );
    case "kite":
      return (
        <g stroke="var(--art-ink)" strokeWidth="6" strokeLinejoin="round">
          <path fill="none" d="M302 283Q413 375 244 363T75 430"/>
          <path fill="var(--art-rose)" d="M172 335l65 57-5-63-48 70zM155 147 233 36l156 36-87 211z"/>
          <path fill="var(--art-butter)" d="M233 36l24 78-102 33zM389 72l-132 42 45 169z"/>
        </g>
      );
    case "school":
      return null;
  }
}

export function Schoolyard({ scene }: { scene: Scene }) {
  return (
    <svg className="patio__scene" data-scene={scene} viewBox="0 0 800 480" preserveAspectRatio="xMaxYMax meet" aria-hidden="true">
      <circle cx="250" cy="147" r="105" fill="var(--art-butter)"/>
      <path fill="var(--art-lilac)" d="M52 306 176 174l32 16 77-60 131 102 118 113z"/>
      <path fill="var(--art-paper)" d="M135 217l41-43 32 16 77-60 48 38-46-16-23 24 7-22-63 50-30-13z"/>
      <path fill="none" stroke="var(--art-ink)" strokeWidth="4" d="M101 97q19-4 27 9 1-19 23-21m139-45q11-2 18 7 7-15 19-13"/>
      <path fill="var(--art-orange)" d="M128 228 800 136v261l-670-16z"/>
      <path fill="var(--art-ink)" d="M160 370v-79a39 44 0 0 1 78-2v96h27V280a46 50 0 0 1 92-1v111h30V268a54 58 0 0 1 108-4v135h38V250a60 65 0 0 1 120-5v155h39V236a70 76 0 0 1 140-6v172H160z"/>
      <path fill="var(--art-lilac)" d="M187 365v-68l35-3v69zm109-1v-80l41-5v86zm128 10v-93l51-4v98zm315 0V259l59-5v124z"/>
      <path fill="var(--art-paper)" d="M111 227 800 120v32l-688 91zm36 67 19-1v75h-19zm88-10 35-3v91h-35zm115-11 45-5v112h-45zm138-12 52-5v122h-52zm159-14 54-4v139h-54z"/>
      <path fill="var(--art-ink)" d="M103 217 800 106v18L105 232z"/>
      <path fill="var(--art-butter)" d="M142 291l30-4v11l-30 3zm86-9 48-5v13l-48 4zm116-14 57-5v15l-57 4zm136-17 65-4v16l-65 4zm159-11 68-5v19l-68 3z"/>
      <path fill="none" stroke="var(--art-ink)" strokeWidth="3" d="M41 135q165 161 460-33"/>
      <path fill="var(--art-berry)" d="M57 149l39 26-44 18zm154 54 46-6-18 44zm177-38 39-20-2 44z"/>
      <path fill="var(--art-butter)" d="M105 179l38 15-33 28zm174 13 40-10-10 40z"/>
      <path fill="var(--art-ink)" d="M155 197l39 6-23 28zm183-20 35-14-2 38z"/>
      <path fill="var(--art-orange)" d="M74 378q141-48 726-5v107H0z"/>
      <path fill="var(--art-peach)" d="M0 405l376-30-201 40 347-23-38 62L0 467z"/>
      <path fill="var(--art-berry)" d="M417 160Q328 86 455 70q-12-57 101-46 53-45 129 2 75-35 115 7v145q-35 39-95 19-85 56-117-12-95 39-104-5-57 32-67-20"/>
      <path fill="var(--art-ink)" d="M534 408q80-49 46-171l-62-64-91-31 91 13-22-58 51 71 45 27-19-89 42 78 45-53 2-64 21 52 86-42-86 70-57 86q-8 99 56 159l-43-7 85 21z"/>
      <path fill="var(--art-rose)" d="M366 127q-40-63 69-61-9-47 86-37 30-48 96-17 38-30 104 14 76-39 101 23l-13 68q-8 38-71 20 7 44-54 47-56 0-46-37-53 30-68-15-62 34-80-10-44 36-67 7-30 20-57-2"/>
      <path fill="var(--art-berry)" d="M462 78q25-25 55 0-29 14-55 0m71 32q-15-20 11-42 12 35-11 42m81-55q17-29 57-9-32 21-57 9m72 79q16-32 55-23-25 29-55 23m-99 29q-25-3-26-22 26-2 26 22"/>
      <defs>
        <path id="patio-bloom" d="M0 0q-25-24 2-21 10 1 7 15 25-13 21 5-3 12-20 6 13 24-6 22-11-1-9-19-22 15-23-2-1-16 28-6"/>
      </defs>
      <g fill="var(--art-peach)">
        <use href="#patio-bloom" transform="translate(420 98) rotate(20) scale(.75)"/>
        <use href="#patio-bloom" transform="translate(554 47) rotate(-18)"/>
        <use href="#patio-bloom" transform="translate(624 99) rotate(40) scale(.68)"/>
        <use href="#patio-bloom" transform="translate(750 62) rotate(25)"/>
        <use href="#patio-bloom" transform="translate(683 155) scale(.45)"/>
      </g>
      <path fill="var(--art-rose)" d="M538 206q-22 0-21 23 19-5 21-23m175 74q-20-4-14-27 21 7 14 27m-179 35q-16-5-18-25 21 8 18 25m154 85q14-27 33-13-8 16-33 13m-102 21q-7-22-32-12 13 18 32 12m144-96q26 0 23-24-18 0-23 24"/>
      <Foreground scene={scene} />
    </svg>
  );
}

export function Wave() {
  return (
    <svg className="patio__wave" viewBox="0 0 1440 48" preserveAspectRatio="none" aria-hidden="true">
      <path d="M0 24Q160-14 376 15T780 20T1120 19T1440 9V48H0z"/>
    </svg>
  );
}

export const illustrations = {
  ballot: (
    <svg className="patio__object" viewBox="0 0 160 108" aria-hidden="true">
      <path fill="var(--art-orange)" d="M9 88q55-19 144 3l-35 13-84-4z"/>
      <path fill="var(--art-ink)" d="M31 41l80-11 24 16-8 44-76 9-19-14z"/>
      <path fill="var(--art-lilac)" d="M23 38l83-12 35 20-93 13z"/>
      <path fill="var(--art-berry)" d="M49 57l85-11-7 47-75 5z"/>
      <path fill="var(--art-ink)" d="M49 40l52-7 11 6-53 8z"/>
      <path fill="var(--art-paper)" d="M62 43 51 9l39-5 10 34z"/>
      <path fill="none" stroke="var(--art-ink)" strokeWidth="5" d="M64 24l10 6 10-17"/>
      <path fill="var(--art-rose)" d="M74 69l37-4-2 14-34 4z"/>
    </svg>
  ),
  wallet: (
    <svg className="patio__object" viewBox="0 0 160 108" aria-hidden="true">
      <path fill="var(--art-rose)" d="M5 93q84-21 145-1-61 20-145 1"/>
      <path fill="var(--art-ink)" d="M23 45Q17 30 34 28l79-10 9 60-86 14z"/>
      <path fill="var(--art-lilac)" d="M35 38 78 1l29 30-38 31z"/>
      <path fill="var(--art-paper)" d="M44 44 105 6l18 37-76 20z"/>
      <path fill="var(--art-berry)" d="M71 34q17-22 28-2T71 34"/>
      <path fill="var(--art-orange)" d="M24 35q2 9 15 7l92-8-2 53-86 9q-14 2-15-11z"/>
      <path fill="var(--art-ink)" d="M136 47l-36 5q-24 15 0 24l35-3z"/>
      <circle fill="var(--art-butter)" cx="105" cy="63" r="6"/>
    </svg>
  ),
  note: (
    <svg className="patio__object" viewBox="0 0 160 108" aria-hidden="true">
      <path fill="var(--art-lilac)" d="M7 87l52-64 84 55-41 26z"/>
      <path fill="var(--art-berry)" d="M37 15l92 18-18 64-88-10z"/>
      <path fill="var(--art-paper)" d="M31 10l93 15-11 69-91-12z"/>
      <path fill="none" stroke="var(--art-ink)" strokeWidth="4" d="M44 31l43 7M40 43l55 9M38 56l32 6"/>
      <path fill="var(--art-ink)" d="M75 78l10-22 51-50 13 13-51 51z"/>
      <path fill="var(--art-orange)" d="M85 56l44-44 14 13-45 45z"/>
      <path fill="var(--art-rose)" d="M107 33l21-21 14 13-21 21z"/>
    </svg>
  ),
  trophy: (
    <svg className="patio__object" viewBox="0 0 160 108" aria-hidden="true">
      <path fill="var(--art-orange)" d="M12 96q58-27 136-6-58 22-136 6"/>
      <g transform="rotate(-7 80 54)">
        <path fill="none" stroke="var(--art-berry)" strokeWidth="9" d="M53 20H25q1 33 42 33m37-33h30q-3 35-42 33"/>
        <path fill="var(--art-orange)" d="M42 8h75q-5 52-31 55v11l19 7H55l18-7V63Q50 58 42 8"/>
        <path fill="var(--art-ink)" d="M49 78h62l4 17H46z"/>
        <path fill="var(--art-butter)" d="M79 14l6 12 15 2-11 10 3 14-13-7-12 7 2-14-10-10 14-2z"/>
        <path fill="var(--art-lilac)" d="M65 83h30v7H65z"/>
      </g>
    </svg>
  ),
};
