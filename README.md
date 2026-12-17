# **EventMesh DSL: jezik i generator koda za event-driven mikroservise** 

## **1. Poslovni / tehnički domen** 

- **Domen:** Razvoj distribuiranih sistema zasnovanih na mikroservisima i asinhronoj komunikaciji preko message brokera (RabbitMQ). 

- **Problem:** Veliki deo posla čini šablonski kod (strukture poruka u više servisa, exchangeovi, redovi, routing key-evi, serijalizacija, HTTP rute, Dockerfile, docker-compose.yml). Ručno održavanje dovodi do neusklađenosti _publisher_ -a i _consumer_ -a (naziv polja, routing key). 

- **Rešenje:** Ceo ugovor sistema (događaji, servisi, ko šta objavljuje i sluša, osnovne REST rute) opisuje se na jednom mestu u kratkom DSL-u, a generator proizvodi izvršivi kostur Go servisa i Docker infrastrukturu. 

- **Opseg:** RabbitMQ kao jedini broker i Go kao jedini ciljni jezik. 

## **2. Način razvoja DSL-a** 

- **Pristup:** Od nule ( _heavyweight_ ), eksterni tekstualni DSL. 

- **Obrazloženje:** UML profil bi vezao projekat za alat za modelovanje (MagicDraw/ Papyrus) i XMI izvoz. Tekstualni DSL je kratak, verzionisan u Git-u, lako se _diff_ -uje i testira, a tim ima potpunu kontrolu nad sintaksom. 

### **Apstraktna sintaksa (metamodel):** 

|**Metaklasa**|**Sadržaj**|
|---|---|
|System|naziv,Broker, listaEvent, listaService|
|Broker|host,port|
|Event|ime, listaField|
|Field|ime, tip (string,int,float,bool,uuid,timestamp), oznaka obaveznosti<br>(required)|



|Service|ime,port,publishes(ref. naEvent),subscribes(ref. naEvent), lista<br>Endpoint|
|---|---|
|Endpoint|HTTP metoda (GET,POST,PUT,DELETE), putanja, ime handler-a|



### **Konkretna sintaksa (primer):** 

Plaintext 

None system ECommerce { broker { host "rabbitmq" port 5672 } event OrderCreated { orderId: uuid required customerId: uuid required totalAmount: float required createdAt: timestamp } event PaymentProcessed { orderId: uuid required success: bool required } service OrderService { port 8081 publishes OrderCreated subscribes PaymentProcessed endpoint POST "/orders" handler CreateOrder endpoint GET "/orders/{id}" handler GetOrder } service PaymentService { port 8082 subscribes OrderCreated publishes PaymentProcessed 

} } 

### **Odluke o semantici:** 

- Jedan _topic exchange_ za ceo sistem; _routing key_ je uvek ime događaja. 

- Svaki servis ima sopstveni red po događaju na koji je pretplaćen. 

- Događaj može imati više _publisher_ -a i više _subscriber_ -a. 

### **Statička semantika (validator):** 

1. Imena Service i Event su jedinstvena. 

2. Portovi servisa su jedinstveni. 

3. Referencijalni integritet (rešava textX cross-referencama). 

4. Događaj sa _subscriber_ -om a bez _publisher_ -a je greška (mrtav događaj); događaj sa _publisher_ -om a bez _subscriber_ -a prijavljuje upozorenje ( _warning_ ). 

5. Imena polja su jedinstvena u okviru događaja i nisu rezervisane reči Go-a. 

6. Imena koja se izvode u Go identifikatore ne smeju da se sudaraju (npr. orderId → OrderID). 

## **3. Šta se koristi za razvoj jezika** 

- **Python + textX** za definisanje gramatike (.tx) i parsiranje u objektni graf (instancu metamodela). 

- **Python** za custom validator (pravila nad modelom sa jasnim porukama o grešci i brojem linije). 

- **pytest** za negativne testove (neispravni .em modeli). 

## **4. Šta se koristi za razvoj generatora** 

- **Obrazac:** _Templates + Metamodel_ (M2T). 

- **Alati:** Python + textX za učitavanje modela, **Jinja2** za šablone. 

- **Šabloni:** event.go.j2, publisher.go.j2, consumer.go.j2, router.go.j2, app.go.j2, go.mod.j2, main.go.j2, Dockerfile.j2, docker-compose.yml.j2. 

- **Pipeline:** parsiranje → validacija → priprema podataka (sortiranje radi determinizma, mapiranje tipova: uuid → string, timestamp → time.Time, float → float64) → renderovanje → upis i čišćenje zastarelih fajlova → gofmt. 

- **Sledljivost i inkrementalni upis:** Svaka generisana datoteka u zaglavlju sadrži komentar o šablonu i elementu modela (bez vremenske oznake). Datoteka u gen/ se prepisuje samo ako se sadržaj promenio. Brišu se isključivo fajlovi unutar gen/ koji nisu proizvedeni u trenutnom pokretanju (a nose zaglavlje generatora); ako se servis ukloni iz modela, njegov direktorijum se ne briše kako se ne bi izgubio ručni kod u internal/. 

- **Go moduli i Docker build:** Ceo output/ deli jedan korenski go.mod (monorepo pristup), čime svi servisi direktno uvoze pkg/mesh bez replace direktiva. Docker _build context_ za 

svaki servis je koren output/, tako da svaki Dockerfile ima pristup i pkg/mesh paketu i kodu svog servisa. 

- **Testiranje generatora:** _Golden-file_ testovi (pytest) nad referentnim modelom i provera kompajliranja (go build ./...) nad generisanim izlazom. 

## **5. Ručno vs. generisano** 

|**Celina**|**Odgovornost**|**Primeri**|
|---|---|---|
|**Framework** _(ručno,_<br>_jednom)_|Zajednička<br>infrastruktura|pkg/mesh: konekcija na RabbitMQ,<br>deklaracija exchange-a i redova,<br>publish, consume sa Ack/Nack, JSON<br>serijalizacija, osnovni HTTP server i<br>logovanje|
|**Generisano** _(gen/)_|Sve što se izvodi iz<br>modela|Struct-ovi događaja i validacije, tipizirani<br>PublisheriConsumer, interfejsi event i<br>HTTP handler-a, registracija HTTP ruta,<br>gen/app/app.go,Dockerfile,docker-<br>compose.yml|
|**Ručno (skeleton**<br>**generisan**<br>**jednom)**|Zavisnosti, ulazna<br>tačka i poslovna<br>logika|Korenskigo.mod, tanakmain.gopo<br>servisu, implementacije handler-a u<br>internal/handlers/(obrada plaćanja,<br>upis porudžbine)|



### **Struktura izlaza:** 

### Plaintext 

None 

output/ 

`├──` go.mod                    [RUČNO (skeleton generisan jednom)] `├──` docker-compose.yml        [GENERISANO] `├──` pkg/mesh/                 [FRAMEWORK] `└──` services/order-service/ 

`├──` Dockerfile            [GENERISANO] 

`├──` main.go               [RUČNO (skeleton generisan jednom)] `├──` gen/                  [GENERISANO, ažurira se inkrementalno] `│ ├──` app/app.go `│ ├──` events/ `│ ├──` messaging/ `│ └──` http/ `└──` internal/handlers/    [RUČNO (skeleton generisan jednom)] 

## **6. Strategija integracije ručnog i generisanog koda** 

1. **Fizičko razdvajanje direktorijuma:** Generator održava isključivo gen/ (upisuje fajlove samo pri promeni sadržaja i briše samo zastarele fajlove unutar gen/ koji nose zaglavlje generatora). Direktorijum internal/ se nikada ne prepisuje, niti se briše direktorijum servisa ako je servis uklonjen iz modela. 

2. **Delegacija preko interfejsa (Event i HTTP handler-i):** 

   - Za svaki događaj na koji je servis pretplaćen generator pravi interfejs, npr. PaymentProcessedHandler { Handle(events.PaymentProcessed) error }. 

   - Za HTTP rute servisa generator pravi interfejs sa metodama koje odgovaraju imenima handler-a iz DSL-a, npr. OrderServiceHTTPHandler { CreateOrder(w http.ResponseWriter, r *http.Request); GetOrder(w http.ResponseWriter, r *http.Request) }. 

   - Programer implementira ove interfejse u internal/handlers/. 

3. **Generisano povezivanje (gen/app/app.go):** Generator kreira gen/app/app.go sa Handlers strukturom (polja za sve event i HTTP handler-e servisa) i funkcijom Run(cfg, handlers) koja automatski povezuje consumer-e i HTTP rute. Time main.go ostaje tanak i stabilan, a svaka nova pretplata ili ruta u modelu automatski ulazi u pokretanje servisa. 

4. **Template Method:** Generisani _consumer_ vodi tok (prijem → deserijalizacija → validacija → poziv handler-a → Ack/Nack), a ručni kod implementira samo srednji korak. 

5. **Kompajler kao zaštita:** Kada se model promeni (npr. novo polje u događaju, nova pretplata ili novi endpoint), go build odmah prijavljuje gde u ručnom kodu nedostaje polje ili implementacija metode. 

6. **Jednokratni skeleton:** Korenski go.mod, main.go i prazni fajlovi u internal/handlers/ generišu se sa TODO komentarima samo ako fajl još ne postoji, čime se čuvaju ručno dodate zavisnosti i poslovna logika. 

7. **Bez zaštićenih zona:** Zaštićene zone u komentarima se ne koriste jer komplikuju generator i podložne su greškama pri ručnim izmenama. 
