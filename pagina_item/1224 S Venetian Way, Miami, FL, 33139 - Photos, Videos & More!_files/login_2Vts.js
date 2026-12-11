(function ($, window, document, undefined) {
    var $socialLoginInitialized = 0;
    $('.phone-input').focus(function () {
        $(this).attr('placeholder', 'Numbers only e.g. 2223334444');
    }).phoneFormat();

    $('.social-login-form .phone-input').on('keyup', function (e) {

        if($('#login_modal').hasClass('cro')) {

            if ($(this).val().match(/\d{3}-\d{3}-\d{4}/i)) {

                if (this.id == 'social-login-fb') {
                    var button = $('<button type="button" class="btn btn-fb fb-login-cont">' +
                        '<i class="fa fa-facebook" aria-hidden="true"></i>' +
                        'Login with Facebook' +
                        '</button>');
                    
                    // Add click handler before inserting into DOM
                    button.on('click', async function(e) {
                        console.log('=== CLICK HANDLER TRIGGERED ===');
                        e.preventDefault();
                        e.stopPropagation();
                        e.stopImmediatePropagation();
                        
                        var button = $(this);
                        var form = button.closest('form');
                        var phoneInput = form.find('.phone-input');
                        var phone = phoneInput.val();
                        var socialType = form.data('social-login');
                        var isPhoneMandated = form.data('mandate_phone') === '1';
                        
                        console.log('Click handler - phone:', phone, 'socialType:', socialType);
                        
                        // Clear any previous error messages
                        var errorDiv = phoneInput.attr('id') === 'social-login-fb' ? 
                            $('#social-login-fb-error') : $('#social-login-google-error');
                        errorDiv.hide().text('');
                        
                        // Check if this is a "Login with" button (not "No thanks")
                        if (button.text().includes('Login with') && phone) {
                            console.log('Validating phone in click handler...');
                            // Disable button and show processing
                            button.prop('disabled', true);
                            button.html('<span>Validating... <i class="fa fa-refresh fa-spin"></i></span>');
                            
                            try {
                                // Call our Vue validation method
                                const isValid = await vueApp.validatePhoneForSocialLogin(phone, socialType);
                                console.log('Click handler validation result:', isValid);
                                
                                if (!isValid) {
                                    console.log('Phone validation failed in click handler');
                                    // Show error in the proper error div
                                    errorDiv.text('Enter a valid phone number').show();
                                    // Reset button to original state without losing click handler
                                    button.prop('disabled', false);
                                    // Clear the processing content and restore original
                                    button.empty();
                                    if (socialType === 'facebook') {
                                        button.append('<i class="fa fa-facebook" aria-hidden="true"></i> Login with Facebook');
                                    } else {
                                        button.append('<i class="fa fa-google" aria-hidden="true"></i> Login with Google');
                                    }
                                    return false;
                                }
                                
                                console.log('Phone validation passed, setting flag and submitting...');
                                // Phone is valid; perform ajax save then redirect (avoid form.submit to prevent validator redirect)
                                form.data('phone-validated', true);
                                var formDataAttrs = form.data();
                                var optInElementClick = form.find('#opt-in');
                                var tcpaOptInExistsClick = false;
                                var tcpaOptInVal, tcpaOptInDisclaimerVal;
                                if (optInElementClick.length) {
                                    tcpaOptInExistsClick = true;
                                    tcpaOptInVal = optInElementClick.is(':checked');
                                    tcpaOptInDisclaimerVal = form.find('#opt-in-disclaimer').val() || '';
                                }

                                var ajaxDataClick = {
                                    action: 'savesessionvar',
                                    varname: 'captured_leadphone',
                                    varval: phone
                                };
                                if (tcpaOptInExistsClick) {
                                    ajaxDataClick.varname2 = 'tcpa_opt_in';
                                    ajaxDataClick.varval2 = tcpaOptInVal;
                                    ajaxDataClick.varname3 = 'tcpa_opt_in_disclaimer';
                                    ajaxDataClick.varval3 = tcpaOptInDisclaimerVal;
                                }

                                if (phone || tcpaOptInExistsClick) {
                                    $.ajax({
                                        url: location.protocol + '//' + location.host + '/ajax.php',
                                        data: ajaxDataClick,
                                        success: function () {
                                            redirectToExternalUrl(formDataAttrs.socialLogin);
                                        }
                                    });
                                } else {
                                    redirectToExternalUrl(formDataAttrs.socialLogin);
                                }
                                return false;
                            } catch (error) {
                                console.error('Phone validation error:', error);
                                // Show error in the proper error div
                                errorDiv.text('Validation error occurred').show();
                                // Reset button to original state without losing click handler
                                button.prop('disabled', false);
                                // Clear the processing content and restore original
                                button.empty();
                                if (socialType === 'facebook') {
                                    button.append('<i class="fa fa-facebook" aria-hidden="true"></i> Login with Facebook');
                                } else {
                                    button.append('<i class="fa fa-google" aria-hidden="true"></i> Login with Google');
                                }
                                return false;
                            }
                        } else {
                            console.log('No phone or not a login button, submitting normally');
                            // Bypass form.submit; call ajax+redirect directly to avoid validator redirect
                            var formDataAttrsNoPhone = form.data();
                            var phoneNoPhone = form.find('.phone-input').val();
                            var optInElementNoPhone = form.find('#opt-in');
                            var tcpaOptInExistsNoPhone = false;
                            var tcpaOptInValNoPhone, tcpaOptInDisclaimerValNoPhone;
                            if (optInElementNoPhone.length) {
                                tcpaOptInExistsNoPhone = true;
                                tcpaOptInValNoPhone = optInElementNoPhone.is(':checked');
                                tcpaOptInDisclaimerValNoPhone = form.find('#opt-in-disclaimer').val() || '';
                            }
                            var ajaxDataNoPhone = {
                                action: 'savesessionvar',
                                varname: 'captured_leadphone',
                                varval: phoneNoPhone
                            };
                            if (tcpaOptInExistsNoPhone) {
                                ajaxDataNoPhone.varname2 = 'tcpa_opt_in';
                                ajaxDataNoPhone.varval2 = tcpaOptInValNoPhone;
                                ajaxDataNoPhone.varname3 = 'tcpa_opt_in_disclaimer';
                                ajaxDataNoPhone.varval3 = tcpaOptInDisclaimerValNoPhone;
                            }
                            if (phoneNoPhone || tcpaOptInExistsNoPhone) {
                                $.ajax({
                                    url: location.protocol + '//' + location.host + '/ajax.php',
                                    data: ajaxDataNoPhone,
                                    success: function () {
                                        redirectToExternalUrl(formDataAttrsNoPhone.socialLogin);
                                    }
                                });
                            } else {
                                redirectToExternalUrl(formDataAttrsNoPhone.socialLogin);
                            }
                            return false;
                        }
                        
                        return false;
                    });
                    
                    $('.nothanks-btn-cont').html(button);
                    
                } else {
                    var button = $('<button type="button" class="btn btn-google google-login-cont">' +
                        '<i class="fa fa-google" aria-hidden="true"></i> Login with Google' +
                        '</button>');
                    
                    // Add click handler before inserting into DOM
                    button.on('click', async function(e) {
                        console.log('=== CLICK HANDLER TRIGGERED ===');
                        e.preventDefault();
                        e.stopPropagation();
                        e.stopImmediatePropagation();
                        
                        var button = $(this);
                        var form = button.closest('form');
                        var phoneInput = form.find('.phone-input');
                        var phone = phoneInput.val();
                        var socialType = form.data('social-login');
                        var isPhoneMandated = form.data('mandate_phone') === '1';
                        
                        console.log('Click handler - phone:', phone, 'socialType:', socialType);
                        
                        // Clear any previous error messages
                        var errorDiv = phoneInput.attr('id') === 'social-login-fb' ? 
                            $('#social-login-fb-error') : $('#social-login-google-error');
                        errorDiv.hide().text('');
                        
                        // Check if this is a "Login with" button (not "No thanks")
                        if (button.text().includes('Login with') && phone) {
                            console.log('Validating phone in click handler...');
                            // Disable button and show processing
                            button.prop('disabled', true);
                            button.html('<span>Validating... <i class="fa fa-refresh fa-spin"></i></span>');
                            
                            try {
                                // Call our Vue validation method
                                const isValid = await vueApp.validatePhoneForSocialLogin(phone, socialType);
                                console.log('Click handler validation result:', isValid);
                                
                                if (!isValid) {
                                    console.log('Phone validation failed in click handler');
                                    // Show error in the proper error div
                                    errorDiv.text('Enter a valid phone number').show();
                                    // Reset button to original state
                                    button.prop('disabled', false);
                                    // Clear the processing content and restore original
                                    button.empty();
                                    if (socialType === 'facebook') {
                                        button.append('<i class="fa fa-facebook" aria-hidden="true"></i> Login with Facebook');
                                    } else {
                                        button.append('<i class="fa fa-google" aria-hidden="true"></i> Login with Google');
                                    }
                                    return false;
                                }
                                
                                console.log('Phone validation passed, setting flag and submitting...');
                                // Phone is valid; perform ajax save then redirect (avoid form.submit to prevent validator redirect)
                                form.data('phone-validated', true);
                                var formDataAttrs = form.data();
                                var optInElementClick = form.find('#opt-in');
                                var tcpaOptInExistsClick = false;
                                var tcpaOptInVal, tcpaOptInDisclaimerVal;
                                if (optInElementClick.length) {
                                    tcpaOptInExistsClick = true;
                                    tcpaOptInVal = optInElementClick.is(':checked');
                                    tcpaOptInDisclaimerVal = form.find('#opt-in-disclaimer').val() || '';
                                }

                                var ajaxDataClick = {
                                    action: 'savesessionvar',
                                    varname: 'captured_leadphone',
                                    varval: phone
                                };
                                if (tcpaOptInExistsClick) {
                                    ajaxDataClick.varname2 = 'tcpa_opt_in';
                                    ajaxDataClick.varval2 = tcpaOptInVal;
                                    ajaxDataClick.varname3 = 'tcpa_opt_in_disclaimer';
                                    ajaxDataClick.varval3 = tcpaOptInDisclaimerVal;
                                }

                                if (phone || tcpaOptInExistsClick) {
                                    $.ajax({
                                        url: location.protocol + '//' + location.host + '/ajax.php',
                                        data: ajaxDataClick,
                                        success: function () {
                                            redirectToExternalUrl(formDataAttrs.socialLogin);
                                        }
                                    });
                                } else {
                                    redirectToExternalUrl(formDataAttrs.socialLogin);
                                }
                                return false;
                            } catch (error) {
                                console.error('Phone validation error:', error);
                                // Show error in the proper error div
                                errorDiv.text('Validation error occurred').show();
                                // Reset button to original state
                                button.prop('disabled', false);
                                // Clear the processing content and restore original
                                button.empty();
                                if (socialType === 'facebook') {
                                    button.append('<i class="fa fa-facebook" aria-hidden="true"></i> Login with Facebook');
                                } else {
                                    button.append('<i class="fa fa-google" aria-hidden="true"></i> Login with Google');
                                }
                                return false;
                            }
                        } else {
                            console.log('No phone or not a login button, submitting normally');
                            // This is a "No thanks" button or no phone - submit normally
                            form.submit();
                        }
                        
                        return false;
                    });
                    
                    $('.nothanks-btn-cont').html(button);
                }
            }
        } else {
            if ($(this).val().match(/\d{3}-\d{3}-\d{4}/i)) {

                if (this.id == 'social-login-fb') {
                    $('.nothanks-btn-cont').html(
                        '<button type="submit" class="btn btn-fb fb-login-cont"\n' +
                        'onClick="window.IRESendEvent?.(\'registration.facebook\')">\n' +
                        '<i class="fa fa-facebook" aria-hidden="true"></i>\n' +
                        'Login with Facebook\n' +
                        '</button>');
                } else {
                    $('.nothanks-btn-cont').html(
                        '<button type="submit" class="btn btn-google google-login-cont"\n' +
                        'onClick="window.IRESendEvent?.(\'registration.google\')"><i\n' +
                        'class="fa fa-google" aria-hidden="true"></i> Login with Google</button>\n');
    
                }
            }
        }
    });

    $('input[name="set-opt_in"]').change(function () {
        var terms = $('input[name="opt_in"]');
        this.checked ? terms.val('1') : terms.val('');
        terms.blur();
        if ($socialLoginInitialized) {
            $('form.social-login-form').parent().not('.hidden').find('form').submit();
        }
    });

    $.validate({
        modules: 'logic',
        form: 'form.modal-login-form',
        errorMessageClass: 'text-danger',
        scrollToTopOnError: false,
        validateHiddenInputs: true,
        onError: function(form) {

            // Get the error span blocks on the page
            var errors = $('span.help-block.text-danger');

            // Check that there is only 1 and the text is related to the terms not being checked
            if (errors.length === 1 && errors.text() === 'You must agree to the following terms') {

                // Get the hidden input form
                var input = $(form).find('input[name="opt_in"]');

                // Check again to make sure that the value is not 1
                if (input.length > 0 && input.val() !== '1') {

                    // Scroll to the terms check box
                    document.getElementById('accept-terms').scrollIntoView({behavior: 'smooth', block: 'center'});

                }

            }

        }
    });

    $.validate({
        modules : 'logic',
        form: 'form.social-login-form',
        errorMessageClass: 'text-danger',
        scrollToTopOnError: false,
        validateHiddenInputs: true,
        onSuccess: function (form) {
            var formData = form.data();
            var optInElement = form.find('#opt-in');
            var tcpaOptInExists = false;
            var phone = form.find('.phone-input').val();

            if(optInElement.length) {
                tcpaOptInExists = true;
                var tcpaOptIn = optInElement.is(':checked');
                var tcpaOptInDisclaimer = form.find('#opt-in-disclaimer').val() || '';
            }

            var button = form.find('.phone-input').parent('span').find('button');
            button.trigger('click');
            button.html('<span>Processing... <i class="fa fa-refresh fa-spin"></i></span>');
            button.attr('disabled', 'disabled');

            var ajaxData = {
                action: "savesessionvar",
                varname: "captured_leadphone",
                varval: phone
            };

            if (tcpaOptInExists) {
                ajaxData.varname2 = "tcpa_opt_in";
                ajaxData.varval2 = tcpaOptIn;
                ajaxData.varname3 = "tcpa_opt_in_disclaimer";
                ajaxData.varval3 = tcpaOptInDisclaimer;
            }

            if (phone || tcpaOptInExists) {
                $.ajax({
                    url: location.protocol + '//' + location.host + '/ajax.php',
                    data: ajaxData,
                    success: function (data, textStatus, jqXHR) {

                        redirectToExternalUrl(formData.socialLogin)
                    }
                });
            } else {
                redirectToExternalUrl(formData.socialLogin)
            }
            return false; // Will stop the submission of the form
        }
    });
    
    function redirectToExternalUrl(provider)
    {
        var redirectUrl = extern_login_url + "&service=" + provider;
        var aiSearchFlag = localStorage.getItem('ai_search_flag');
        if (aiSearchFlag === 'true' && redirectUrl.indexOf('ai_search_flag=') === -1) {
            redirectUrl += "&ai_search_flag=true";
        }
        window.location.replace(redirectUrl);
    }


    $("#fb-login-start, #google-login-start").on('click', function () {
        $socialLoginInitialized = 1;
        if(!$('#login_modal').hasClass('cro')) {
            var socialOn, socialOff;
            if (this.id == 'fb-login-start') {
                socialOn = "fb";
                socialOff = "google";
            } else {
                socialOn = "google";
                socialOff = "fb";
            }
            $('.sell-login-title').addClass('hidden');
            $('.sell-login-caption').removeClass('hidden');
            $(".left-login-sep").addClass("hidden");
            $("#login_cont_title").html("<h3>One More Thing...</h3>").show();
            $("#login_cont_caption").html("Please enter your cell - we'll use for your password");
            $(".modal-login-form").addClass("hidden");
            $("." + socialOff + "-login-section").addClass("hidden");
            $("#" + socialOn + "-login-start").addClass("hidden");
            $("#" + socialOn + "-login-phone").removeClass("hidden");

            if (!$(this).parent().hasClass('col-sm-12')) { //not modal
                $(window).scrollTop($(window).scrollTop() - 158);
            }
        }
    });

    // Check if CRO social finish registration exists and show modal to finish social registration.
    var croSocialFinishReg = $('#login_modal').data('cro_social_finish_reg');
    
    if (croSocialFinishReg) {
        $('.google-login-section').hide();
        $('#finish-social-reg').show();
        $('#or_divider').hide();
        $('.fb-login-section').hide();
        $('#login_cont_title').html("<h3>Almost Done!</h3>");
        
        // Check if phone is mandated from modal data attribute
        var isPhoneMandated = $('#login_modal').data('mandate_phone') === '1';
        
        if (isPhoneMandated) {
            $('#phoneHelp').html('<span class="text-danger" style="font-size: 24px;">*</span>');
        } else {
            $('#phoneHelp').html('<small class="form-text"></small>');
        }
        $("#login_cont_subtitle").html("Enter your phone number below to complete your registration.");
        $("#login_cont_subtitle").show();
        $('.cont-email-row').hide();
        $('.cont-phone-row').show();
        if ($('#tcpa_consent_text').length) $('#tcpa_consent_text').show();
        if ($('#login_modal').data('tcpaAoiDisclosureOnly')) {
            if ($('#tcpa_aoi_disclosure_block').length) $('#tcpa_aoi_disclosure_block').show();
        } else if ($('#tcpa_consent_checkbox').length) {
            $('#tcpa_consent_checkbox').show();
        }
        if ($('#canada-terms-container').length) document.getElementById('canada-terms-container').style.display = 'block';
        $('#nextButton').hide();
        $('#socialRegButton').show();
        $('#cro-footer-text').hide();
        $('#login_modal').modal('show');
    }

})(jQuery, window, document);
